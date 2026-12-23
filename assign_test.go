package squill_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

type sqlQuery interface{ ToSQL() (string, []any, error) }

func renderSQL(t *testing.T, name string, q sqlQuery) (string, []any) {
	t.Helper()
	sql, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return sql, args
}

// renderSame asserts that the typed form renders exactly like the untyped
// string form on the same factory.
func renderSame(t *testing.T, name string, typed, plain sqlQuery) {
	t.Helper()
	a, aa := renderSQL(t, name+" typed", typed)
	b, ba := renderSQL(t, name+" plain", plain)
	if a != b {
		t.Errorf("%s: SQL differs\n typed: %s\n plain: %s", name, a, b)
	}
	if !reflect.DeepEqual(aa, ba) {
		t.Errorf("%s: args differ\n typed: %#v\n plain: %#v", name, aa, ba)
	}
}

func TestTypedAssignMatchesSetAcrossDialects(t *testing.T) {
	for _, f := range factories() {
		typed := f.db.Update(users).Assign(
			usersName.Assign("bob"),
			usersID.AssignExpr(squill.Raw("3")),
		)
		plain := f.db.Update(users).
			Set(usersName.Name(), "bob").
			Set(usersID.Name(), squill.Raw("3"))
		renderSame(t, f.name+" update", typed, plain)
		if sql, args := renderSQL(t, f.name, typed); !strings.Contains(sql, "SET ") || len(args) != 1 {
			t.Errorf("%s: unexpected render %q args %#v", f.name, sql, args)
		}
	}
}

func TestTypedAssignExprAndExcluded(t *testing.T) {
	sql, args := renderSQL(t, "assign expr", pg.Default.Update(users).
		Assign(usersName.AssignExpr(pg.Now())))
	if !strings.Contains(sql, `SET "name" = now()`) || len(args) != 0 {
		t.Errorf("AssignExpr(pg.Now()) = %q args %#v", sql, args)
	}

	// ExcludedAssign / ExcludedField / DoUpdateFields / OnConflictFields match
	// the string-based upsert API on every dialect.
	for _, f := range factories() {
		typed := f.db.InsertInto(users).Columns("id", "name").Values(int64(1), "a").
			OnConflictFields(usersID).DoUpdateFields(usersName)
		plain := f.db.InsertInto(users).Columns("id", "name").Values(int64(1), "a").
			OnConflict("id").DoUpdate("name")
		renderSame(t, f.name+" do update fields", typed, plain)

		excluded := f.db.InsertInto(users).Columns("id", "name").Values(int64(1), "a").
			OnConflict("id").DoUpdateSet(usersName.ExcludedAssign())
		excludedPlain := f.db.InsertInto(users).Columns("id", "name").Values(int64(1), "a").
			OnConflict("id").DoUpdateSet(squill.Assign("name", squill.Excluded[any]("name")))
		renderSame(t, f.name+" excluded assign", excluded, excludedPlain)

		viaField := f.db.InsertInto(users).Columns("id", "name").Values(int64(1), "a").
			OnConflict("id").DoUpdateSet(usersName.AssignExpr(squill.ExcludedField(usersName)))
		renderSame(t, f.name+" excluded field", viaField, excludedPlain)
	}
}

func TestTypedInsertRow(t *testing.T) {
	for _, f := range factories() {
		typed := f.db.InsertInto(users).Row(
			usersID.Assign(int64(1)),
			usersEmail.Assign("a@x"),
		)
		plain := f.db.InsertInto(users).Columns("id", "email").Values(int64(1), "a@x")
		renderSame(t, f.name+" row", typed, plain)

		multi := f.db.InsertInto(users).
			Row(usersID.Assign(int64(1)), usersEmail.Assign("a@x")).
			Row(usersID.Assign(int64(2)), usersEmail.Assign("b@x"))
		multiPlain := f.db.InsertInto(users).Columns("id", "email").
			Values(int64(1), "a@x").Values(int64(2), "b@x")
		renderSame(t, f.name+" multi row", multi, multiPlain)
	}

	// Columns set beforehand must match the Row order.
	pre := pg.Default.InsertInto(users).Columns("id", "email").
		Row(usersID.Assign(int64(1)), usersEmail.Assign("a@x"))
	plain := pg.Default.InsertInto(users).Columns("id", "email").Values(int64(1), "a@x")
	renderSame(t, "row after columns", pre, plain)

	// Row + upsert combines the two typed forms.
	up := pg.Default.InsertInto(users).
		Row(usersID.Assign(int64(1)), usersEmail.Assign("a@x")).
		OnConflictFields(usersID).DoUpdateFields(usersEmail)
	upPlain := pg.Default.InsertInto(users).Columns("id", "email").Values(int64(1), "a@x").
		OnConflict("id").DoUpdate("email")
	renderSame(t, "row upsert", up, upPlain)
}

func TestTypedAssignmentFailureModes(t *testing.T) {
	tbl := squill.T("t")
	var zero squill.Value[string]

	expectErr := func(name string, q sqlQuery, wants ...string) {
		t.Helper()
		sql, args, err := q.ToSQL()
		if err == nil {
			t.Fatalf("%s: expected error, got %q %#v", name, sql, args)
		}
		if sql != "" || args != nil {
			t.Errorf("%s: leaked sql %q args %#v", name, sql, args)
		}
		for _, w := range wants {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: error = %q, want %q", name, err, w)
			}
		}
	}

	expectErr("zero field assign", pg.Default.Update(tbl).Assign(zero.Assign("x")), "column field")
	expectErr("value not a column", pg.Default.Update(tbl).Assign(squill.Val("x").AssignExpr(squill.Raw("1"))), "column field")
	expectErr("nil expr", pg.Default.Update(tbl).Assign(usersName.AssignExpr(nil)), "requires an expression")
	expectErr("zero field excluded", pg.Default.Update(tbl).Assign(zero.ExcludedAssign()), "column field")
	expectErr("excluded field zero", pg.Default.Select(squill.ExcludedField(zero)), "column field")
	expectErr("row zero field", pg.Default.InsertInto(tbl).Row(zero.Assign("x")), "column field")
	expectErr("row empty", pg.Default.InsertInto(tbl).Row(), "at least one assignment")
	expectErr("row mismatch", pg.Default.InsertInto(tbl).Columns("a", "b").Row(
		squill.NewField[string](tbl, "b").Assign("x"),
		squill.NewField[string](tbl, "a").Assign("y")), "do not match")
	expectErr("rows differing order", pg.Default.InsertInto(tbl).
		Row(squill.NewField[string](tbl, "a").Assign("x"), squill.NewField[string](tbl, "b").Assign("y")).
		Row(squill.NewField[string](tbl, "b").Assign("y"), squill.NewField[string](tbl, "a").Assign("x")),
		"do not match")
	expectErr("on conflict zero field", pg.Default.InsertInto(tbl).Columns("a").Values("x").
		OnConflictFields(zero).DoUpdate("a"), "column field")
	expectErr("do update zero field", pg.Default.InsertInto(tbl).Columns("a").Values("x").
		OnConflict("a").DoUpdateFields(zero), "column field")
	expectErr("do update empty", pg.Default.InsertInto(tbl).Columns("a").Values("x").
		OnConflict("a").DoUpdateFields(), "at least one field")
}

func TestTypedAssignCheckedFieldValidation(t *testing.T) {
	tbl := squill.T("t")
	retry := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)

	// Valid checked assignment renders identically to the untyped Set form.
	typed := pg.Default.Update(tbl).Assign(retry.Assign(int64(7)))
	plain := pg.Default.Update(tbl).Set("retry", int64(7))
	renderSame(t, "checked assign", typed, plain)

	bad := int64(5_000_000_000)
	for name, q := range map[string]sqlQuery{
		"update assign": pg.Default.Update(tbl).Assign(retry.Assign(bad)),
		"insert row":    pg.Default.InsertInto(tbl).Row(retry.Assign(bad)),
	} {
		sql, args, err := q.ToSQL()
		if err == nil || sql != "" || args != nil {
			t.Errorf("%s: expected fail-closed error, got sql %q args %#v err %v", name, sql, args, err)
			continue
		}
		for _, w := range []string{`column "retry"`, "(int4)", "out of range"} {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("%s: error = %q, want %q", name, err, w)
			}
		}
		if strings.Contains(err.Error(), "5000000000") {
			t.Errorf("%s: error must not echo the bound value: %q", name, err)
		}
	}

	name := squill.NewFieldChecked[string](tbl, "name", squill.SQLVarchar(3))
	expectErrContains(t, "checked text assign", pg.Default.Update(tbl).Assign(name.Assign("abcd")), "varchar(3)")
}

func TestTypedAssignMySQLQualifiedJoinUpdate(t *testing.T) {
	q, _ := renderSQL(t, "mysql qualified", mysql.Default.Update(users).
		Join(orders, ordersUserID.EqField(usersID)).
		Assign(usersName.Assign("x")))
	plain, _ := renderSQL(t, "mysql qualified plain", mysql.Default.Update(users).
		Join(orders, ordersUserID.EqField(usersID)).
		Set("users.name", "x"))
	if q != plain {
		t.Errorf("qualified join update differs\n typed: %s\n plain: %s", q, plain)
	}
	if !strings.Contains(q, "SET `users`.`name` = ?") {
		t.Errorf("expected qualified SET column: %s", q)
	}

	// Single-table update stays unqualified.
	simple, _ := renderSQL(t, "mysql simple", mysql.Default.Update(users).Assign(usersName.Assign("x")))
	if !strings.Contains(simple, "SET `name` = ?") {
		t.Errorf("single-table update should be unqualified: %s", simple)
	}

	// PostgreSQL UPDATE ... FROM keeps the SET column unqualified.
	from, _ := renderSQL(t, "pg from", pg.Default.Update(users).
		Assign(usersName.Assign("x")).
		From(orders).Where(ordersUserID.EqField(usersID)))
	if strings.Contains(from, `SET "users"."name"`) || !strings.Contains(from, `SET "name" = $1`) {
		t.Errorf("UPDATE FROM must keep SET unqualified: %s", from)
	}
}

func TestTypedAssignNilAndNull(t *testing.T) {
	tbl := squill.T("t")
	deleted := squill.NewField[*time.Time](tbl, "deleted_at")

	// A pointer field accepts nil as the bound NULL parameter.
	typed := pg.Default.Update(tbl).Assign(deleted.Assign(nil))
	plain := pg.Default.Update(tbl).Set("deleted_at", nil)
	tsql, targs := renderSQL(t, "typed nil", typed)
	psql, _ := renderSQL(t, "plain nil", plain)
	if tsql != psql {
		t.Errorf("nil assign SQL differs\n typed: %s\n plain: %s", tsql, psql)
	}
	if len(targs) != 1 || targs[0] != (*time.Time)(nil) {
		t.Errorf("typed nil args = %#v", targs)
	}

	// The explicit literal NULL stays argument-free.
	notNull := pg.Default.Update(tbl).Assign(
		squill.NewField[time.Time](tbl, "deleted_at").AssignExpr(squill.Null[time.Time]()))
	sql, args := renderSQL(t, "null literal", notNull)
	if !strings.Contains(sql, `SET "deleted_at" = NULL`) || len(args) != 0 {
		t.Errorf("AssignExpr(Null) = %q args %#v", sql, args)
	}
}
