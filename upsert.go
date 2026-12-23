package squill

import (
	"errors"
	"fmt"
)

// UpsertStyle describes which upsert syntax a dialect uses.
type UpsertStyle int

const (
	UpsertStyleNone UpsertStyle = iota
	UpsertStyleOnConflict
	UpsertStyleOnDuplicateKey
	UpsertStyleMerge
)

// Assignment is one SET item for an UPDATE, INSERT row or upsert update. Build
// it with Assign (column name string) or a typed field's Assign / AssignExpr /
// ExcludedAssign methods. Unknown or malformed fields fail closed at ToSQL.
type Assignment struct {
	col string
	val Expr
	tbl *Table // optional source table for qualified UPDATE ... JOIN sets
	err error
}

// Assign builds an upsert update assignment col = value. Expr values (Excluded,
// Raw, Val, ...) render as SQL; other Go values are bound as parameters.
func Assign(col string, val any) Assignment {
	return Assignment{col: col, val: toValueExpr(val)}
}

type upsertClause struct {
	target        []string
	constraint    string
	constraintSet bool
	doNothing     bool
	targetWhere   []Expr
	assignments   []Assignment
}

// UpsertBuilder configures an upsert clause started by InsertBuilder.OnConflict.
type UpsertBuilder struct {
	insert *InsertBuilder
	clause *upsertClause
}

// OnConflict starts an upsert clause. target lists the conflict-key columns:
// used as the conflict target by PostgreSQL/SQLite, as the MERGE join condition
// by Oracle, and ignored by MySQL (which reacts to any unique key). Required
// for DoUpdate on PostgreSQL, SQLite and Oracle.
//
//	db.InsertInto(users).Columns("email", "name").Values("a@x", "A").
//	    OnConflict("email").DoUpdate("name")
func (b *InsertBuilder) OnConflict(target ...string) *UpsertBuilder {
	u := &upsertClause{target: append([]string(nil), target...)}
	b.upsert = u
	return &UpsertBuilder{insert: b, clause: u}
}

// OnConstraint sets ON CONFLICT ON CONSTRAINT name as the conflict target
// instead of a column list (PostgreSQL only; other dialects return
// *UnsupportedError, FeatureUpsertOnConstraint). Use with OnConflict() with no
// target columns:
//
//	InsertInto(users).Columns("email", "name").Values("a@x", "A").
//	    OnConflict().OnConstraint("users_email_key").DoUpdate("name")
func (u *UpsertBuilder) OnConstraint(name string) *UpsertBuilder {
	u.clause.constraint = name
	u.clause.constraintSet = true
	return u
}

// TargetWhere adds a partial-index predicate to the conflict target:
// ON CONFLICT (cols) WHERE predicate DO ... (PostgreSQL, SQLite). Conditions are
// ANDed and nil entries skipped; values are bound. Cannot be combined with
// OnConstraint (PostgreSQL rejects that form) and is unsupported on MySQL/Oracle
// (*UnsupportedError, FeatureUpsertTargetWhere).
//
//	InsertInto(users).Columns("id", "email", "active").
//	    Values(1, "a@x", true).
//	    OnConflict("email").TargetWhere(Existing[bool]("active").Eq(true)).
//	    DoUpdate("email")
func (u *UpsertBuilder) TargetWhere(conds ...any) *UpsertBuilder {
	u.clause.targetWhere = appendConds(u.clause.targetWhere, conds...)
	return u
}

// DoUpdate updates the given columns from the incoming row:
// col = EXCLUDED.col (PostgreSQL/SQLite), col = new_row.col (MySQL), or
// col = sqlb_s.col in the MERGE source (Oracle). For explicit expressions use
// DoUpdateSet.
func (u *UpsertBuilder) DoUpdate(cols ...string) *InsertBuilder {
	u.clause.doNothing = false
	for _, col := range cols {
		u.clause.assignments = append(u.clause.assignments, Assignment{col: col, val: excludedExpr{col: col}})
	}
	return u.insert
}

// DoUpdateSet is DoUpdate with explicit Assign(...) items, for example
// Assign("updated_at", Raw("CURRENT_TIMESTAMP")).
func (u *UpsertBuilder) DoUpdateSet(assignments ...Assignment) *InsertBuilder {
	u.clause.doNothing = false
	u.clause.assignments = append(u.clause.assignments, assignments...)
	return u.insert
}

// DoNothing ignores conflicting rows. Native on PostgreSQL and SQLite; MySQL
// (INSERT IGNORE also suppresses unrelated errors) and Oracle return
// *UnsupportedError (FeatureUpsertDoNothing).
func (u *UpsertBuilder) DoNothing() *InsertBuilder {
	u.clause.doNothing = true
	u.clause.assignments = nil
	return u.insert
}

// Excluded refers to the value of a column in the row proposed for insertion:
// EXCLUDED."col" (PostgreSQL/SQLite), new_row.`col` (MySQL) or sqlb_s."col"
// (Oracle MERGE source). It is generic in the column's Go type so the result
// composes with predicates/arithmetic:
//
//	Assign("visits", Add(Excluded[int64]("visits"), Val(int64(1))))
//	Assign("name", Excluded[string]("name"))
//
// Only meaningful inside upsert assignments.
func Excluded[T any](col string) Value[T] {
	return NewValue[T](excludedExpr{col: col})
}

type excludedExpr struct{ col string }

func (e excludedExpr) writeSQL(c *ctx) {
	switch c.d.UpsertStyle() {
	case UpsertStyleOnConflict:
		c.write("EXCLUDED.")
		c.ident(e.col)
	case UpsertStyleOnDuplicateKey:
		c.write("new_row.")
		c.ident(e.col)
	case UpsertStyleMerge:
		c.write("sqlb_s.")
		c.ident(e.col)
	default:
		c.unsupported(FeatureUpsert)
	}
}

// Existing refers to a column of the row already stored in the target table
// inside a conditional upsert's Where(...): it renders unqualified on
// PostgreSQL/SQLite ON CONFLICT and as sqlb_t."col" for Oracle MERGE, so the
// same condition works across dialects:
//
//	OnConflict("email").DoUpdate("name").
//	    Where(Existing[bool]("locked").Eq(false))
//
// Only meaningful inside InsertBuilder.Where for an upsert update.
func Existing[T any](col string) Value[T] {
	return NewValue[T](existingExpr{col: col})
}

type existingExpr struct{ col string }

func (e existingExpr) writeSQL(c *ctx) {
	switch c.d.UpsertStyle() {
	case UpsertStyleOnConflict:
		// Qualify with the target table/alias: PostgreSQL rejects an
		// unqualified target column in ON CONFLICT ... WHERE as ambiguous with
		// EXCLUDED."col" (SQLite accepts the qualified form too).
		switch t := c.upsertTarget.(type) {
		case *Table:
			if t.alias != "" {
				c.ident(t.alias)
			} else {
				writeTableName(c, t.schema, t.name)
			}
			c.writeByte('.')
		case rawExpr:
			if t.s != "" && len(t.args) == 0 {
				c.write(t.s)
				c.writeByte('.')
			}
		}
		c.ident(e.col)
	case UpsertStyleOnDuplicateKey:
		c.ident(e.col)
	case UpsertStyleMerge:
		c.write("sqlb_t.")
		c.ident(e.col)
	default:
		c.unsupported(FeatureUpsert)
	}
}

func writeIdentList(c *ctx, cols []string) {
	for i, col := range cols {
		if i > 0 {
			c.write(", ")
		}
		c.ident(col)
	}
}

func writeAssignments(c *ctx, assignments []Assignment) {
	for i, a := range assignments {
		if a.err != nil {
			c.fail(a.err)
			return
		}
		if a.col == "" {
			c.fail(errors.New("squill: assignment requires a column name"))
			return
		}
		if i > 0 {
			c.write(", ")
		}
		c.ident(a.col)
		c.write(" = ")
		a.val.writeSQL(c)
		if c.err != nil {
			return
		}
	}
}

// writeUpsertTailOnConflict renders the PostgreSQL/SQLite ON CONFLICT tail
// (after VALUES ...).
func (b *InsertBuilder) writeUpsertTailOnConflict(c *ctx) {
	u := b.upsert
	if !u.doNothing && u.constraint == "" && len(u.target) == 0 {
		c.fail(errors.New("squill: OnConflict(...).DoUpdate requires conflict target columns or OnConstraint"))
		return
	}
	c.write(" ON CONFLICT")
	if u.constraint != "" {
		c.write(" ON CONSTRAINT ")
		c.ident(u.constraint)
	} else if len(u.target) > 0 {
		c.write(" (")
		writeIdentList(c, u.target)
		c.writeByte(')')
	}
	if len(u.targetWhere) > 0 {
		writeCondClause(c, " WHERE ", u.targetWhere)
	}
	if u.doNothing {
		c.write(" DO NOTHING")
		return
	}
	c.write(" DO UPDATE SET ")
	writeAssignments(c, u.assignments)
	if len(b.updateWhere) > 0 {
		writeCondClause(c, " WHERE ", b.updateWhere)
	}
}

// writeUpsertTailMySQL renders the MySQL row alias + ON DUPLICATE KEY UPDATE tail.
func (b *InsertBuilder) writeUpsertTailMySQL(c *ctx) {
	c.write(" AS new_row ON DUPLICATE KEY UPDATE ")
	writeAssignments(c, b.upsert.assignments)
}

// writeUpsertMerge rewrites the INSERT as an Oracle MERGE statement. The source
// subquery is built from the Values rows (SELECT ... FROM dual UNION ALL ...),
// so binding order stays "row values first, then assignment values".
func (b *InsertBuilder) writeUpsertMerge(c *ctx) {
	u := b.upsert
	if len(b.cols) == 0 {
		c.fail(errors.New("squill: Oracle upsert (MERGE) requires Columns"))
		return
	}
	if len(u.target) == 0 {
		c.fail(errors.New("squill: Oracle upsert (MERGE) requires OnConflict target columns"))
		return
	}
	for _, t := range u.target {
		found := false
		for _, col := range b.cols {
			if col == t {
				found = true
				break
			}
		}
		if !found {
			c.fail(fmt.Errorf("squill: Oracle upsert target column %q must be listed in Columns", t))
			return
		}
	}
	for _, a := range u.assignments {
		for _, t := range u.target {
			if a.col == t {
				c.fail(fmt.Errorf("squill: Oracle MERGE cannot update conflict target column %q", a.col))
				return
			}
		}
	}

	writeWith(c, b.with)
	c.write("MERGE INTO ")
	b.into.writeSQL(c)
	c.write(" sqlb_t USING (")
	for ri, row := range b.rows {
		if ri > 0 {
			c.write(" UNION ALL ")
		}
		c.write("SELECT ")
		for ci, v := range row {
			if ci > 0 {
				c.write(", ")
			}
			v.writeSQL(c)
			if ri == 0 {
				c.write(" AS ")
				c.ident(b.cols[ci])
			}
		}
		c.write(" FROM dual")
	}
	c.write(") sqlb_s ON (")
	for i, t := range u.target {
		if i > 0 {
			c.write(" AND ")
		}
		c.write("sqlb_t.")
		c.ident(t)
		c.write(" = sqlb_s.")
		c.ident(t)
	}
	c.write(") WHEN MATCHED THEN UPDATE SET ")
	writeAssignments(c, u.assignments)
	if len(b.updateWhere) > 0 {
		writeCondClause(c, " WHERE ", b.updateWhere)
	}
	c.write(" WHEN NOT MATCHED THEN INSERT (")
	writeIdentList(c, b.cols)
	c.write(") VALUES (")
	for i, col := range b.cols {
		if i > 0 {
			c.write(", ")
		}
		c.write("sqlb_s.")
		c.ident(col)
	}
	c.writeByte(')')
}

// writeInsertAll emulates a multi-row INSERT on Oracle:
// INSERT ALL INTO t (cols) VALUES (...) INTO t (cols) VALUES (...) SELECT 1 FROM DUAL
func (b *InsertBuilder) writeInsertAll(c *ctx) {
	writeWith(c, b.with)
	c.write("INSERT ALL")
	for _, row := range b.rows {
		c.write(" INTO ")
		b.into.writeSQL(c)
		if len(b.cols) > 0 {
			c.write(" (")
			writeIdentList(c, b.cols)
			c.writeByte(')')
		}
		c.write(" VALUES (")
		for j, v := range row {
			if j > 0 {
				c.write(", ")
			}
			v.writeSQL(c)
		}
		c.writeByte(')')
	}
	c.write(" SELECT 1 FROM DUAL")
}
