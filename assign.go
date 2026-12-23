package squill

import (
	"errors"
	"fmt"
	"strings"
)

// ---------- typed assignment descriptors (0.4.3) ----------

// assignmentColumn extracts the column name and source table from a typed
// value; anything that is not a column field fails closed.
func (v Value[T]) assignmentColumn() (string, *Table, error) {
	col, ok := v.node.(columnNode)
	if !ok || col.name == "" {
		return "", nil, errors.New("squill: typed assignment requires a column field (NewField/NewFieldChecked)")
	}
	return col.name, col.table, nil
}

// Assign returns the assignment `col = x` for a typed field: the value is
// bound and T-checked, and a checked column also validates its SQL domain at
// ToSQL (NewFieldChecked).
//
//	pg.Update(users).Assign(
//	    userColRoles.Assign(roles),
//	    userColUpdatedAt.AssignExpr(pg.Now()),
//	).Where(userColEmail.Eq(email))
//
// The column name comes from the field (never a string). A zero or derived
// Value (not a column field) fails closed at ToSQL.
func (v Value[T]) Assign(x T) Assignment {
	col, tbl, err := v.assignmentColumn()
	if err != nil {
		return Assignment{err: err}
	}
	return Assignment{col: col, val: v.bindValue(x), tbl: tbl}
}

// AssignExpr returns the assignment `col = x` where x is a SQL expression
// (a helper such as pg.Now(), Raw, ExcludedField, Null[T](), ...). The column
// name comes from the typed field. Use Assign for a bound Go value.
func (v Value[T]) AssignExpr(x Expr) Assignment {
	col, tbl, err := v.assignmentColumn()
	if err != nil {
		return Assignment{err: err}
	}
	if x == nil {
		return Assignment{err: errors.New("squill: AssignExpr requires an expression")}
	}
	return Assignment{col: col, val: x, tbl: tbl}
}

// ExcludedAssign returns an upsert assignment `col = excluded.col` (the
// dialect's proposed-row spelling: EXCLUDED on PostgreSQL/SQLite, new_row on
// MySQL, the MERGE source on Oracle).
func (v Value[T]) ExcludedAssign() Assignment {
	col, tbl, err := v.assignmentColumn()
	if err != nil {
		return Assignment{err: err}
	}
	return Assignment{col: col, val: excludedExpr{col: col}, tbl: tbl}
}

// ExcludedField refers to the value of f's column in the row proposed for
// insertion in an upsert expression: EXCLUDED."col" / new_row.`col` /
// sqlb_s."col". It is the typed counterpart of Excluded[T](col string).
func ExcludedField[T any](f Value[T]) Value[T] {
	name := f.Name()
	if name == "" {
		return NewValue[T](Err(errors.New("squill: ExcludedField requires a column field (NewField)")))
	}
	return NewValue[T](excludedExpr{col: name})
}

// Assign adds typed assignments to UPDATE SET. Set(col string, val any) stays
// for untyped columns; Assign takes field-built descriptors:
//
//	pg.Update(users).Assign(userColRoles.Assign(roles), userColUpdatedAt.AssignExpr(pg.Now()))
//
// A single-table UPDATE renders the same unqualified column as Set(f.Name(), v);
// with MySQL's multi-table UPDATE ... JOIN the column is qualified from the
// field's table/alias.
func (b *UpdateBuilder) Assign(assigns ...Assignment) *UpdateBuilder {
	b.sets = append(b.sets, assigns...)
	return b
}

// Row appends one INSERT row from typed assignments, deriving the column list
// from the fields on the first call:
//
//	pg.InsertInto(credTbl).Row(
//	    credColUserEmail.Assign(email),
//	    credColProvider.Assign(provider),
//	)
//
// Further Row calls must list the same columns in the same order (as Columns
// does); a mismatch, a malformed field or an empty call fails closed at ToSQL.
// AssignExpr covers expressions such as pg.Now() or squill.Null[T]().
func (b *InsertBuilder) Row(assigns ...Assignment) *InsertBuilder {
	if b.err != nil {
		return b
	}
	if len(assigns) == 0 {
		b.err = errors.New("squill: Row requires at least one assignment")
		return b
	}
	names := make([]string, len(assigns))
	row := make([]Expr, len(assigns))
	for i, a := range assigns {
		if a.err != nil {
			b.err = a.err
			return b
		}
		if a.col == "" {
			b.err = errors.New("squill: Row assignment requires a column name")
			return b
		}
		names[i] = a.col
		row[i] = a.val
	}
	if len(b.cols) == 0 {
		b.cols = names
	} else if !sameStrings(b.cols, names) {
		b.err = fmt.Errorf("squill: Row columns (%s) do not match the INSERT column list (%s)",
			strings.Join(names, ", "), strings.Join(b.cols, ", "))
		return b
	}
	b.rows = append(b.rows, row)
	return b
}

// OnConflictFields is the typed OnConflict: it takes column fields of any type
// (so heterogeneous keys pass together) and uses their column names as the
// conflict target.
//
//	pg.InsertInto(credTbl).Columns(...).Values(...).
//	    OnConflictFields(credColUserEmail, credColProvider).
//	    DoUpdateFields(credColCiphertext)
func (b *InsertBuilder) OnConflictFields(fields ...interface{ Name() string }) *UpsertBuilder {
	names := make([]string, 0, len(fields))
	for _, f := range fields {
		if f == nil {
			b.err = errors.New("squill: OnConflictFields requires a column field (NewField)")
			continue
		}
		name := f.Name()
		if name == "" {
			b.err = errors.New("squill: OnConflictFields requires a column field (NewField)")
			continue
		}
		names = append(names, name)
	}
	if b.err != nil {
		// Still create the clause so a follow-up DoUpdateFields cannot panic;
		// ToSQL fails on b.err first.
		return b.OnConflict(names...)
	}
	return b.OnConflict(names...)
}

// DoUpdateFields is the typed DoUpdate: each field becomes `col = excluded.col`.
func (u *UpsertBuilder) DoUpdateFields(fields ...interface{ Name() string }) *InsertBuilder {
	assigns := make([]Assignment, 0, len(fields))
	for _, f := range fields {
		if f == nil {
			u.insert.err = errors.New("squill: DoUpdateFields requires a column field (NewField)")
			return u.insert
		}
		name := f.Name()
		if name == "" {
			u.insert.err = errors.New("squill: DoUpdateFields requires a column field (NewField)")
			return u.insert
		}
		assigns = append(assigns, Assignment{col: name, val: excludedExpr{col: name}})
	}
	if len(assigns) == 0 {
		u.insert.err = errors.New("squill: DoUpdateFields requires at least one field")
		return u.insert
	}
	return u.DoUpdateSet(assigns...)
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
