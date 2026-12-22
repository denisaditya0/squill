package pg_test

import (
	"reflect"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// TestAnyOf covers the single-array-bind shape: col = ANY($1) with one args
// entry, unlike In(...) which binds one parameter per value.
func TestAnyOf(t *testing.T) {
	tbl := squill.T("events")
	env := squill.NewUnqualifiedField[string]("env")

	sql, args, err := pg.Default.Select(squill.NewUnqualifiedField[int64]("id")).From(tbl).
		Where(pg.AnyOf(env, []string{"prd", "sit"})).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT "id" FROM "events" WHERE ("env" = ANY($1))`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if !reflect.DeepEqual(args, []any{[]string{"prd", "sit"}}) {
		t.Errorf("args = %#v, want one []string argument", args)
	}
}

// TestAnyOfVersusIn pins the difference that decides which to use on a JSON
// transport: AnyOf binds once, In binds per value.
func TestAnyOfVersusIn(t *testing.T) {
	tbl := squill.T("events")
	env := squill.NewUnqualifiedField[string]("env")
	vals := []string{"a", "b", "c"}

	anySQL, anyArgs, err := pg.Default.Select(squill.NewUnqualifiedField[int64]("id")).From(tbl).
		Where(pg.AnyOf(env, vals)).ToSQL()
	if err != nil {
		t.Fatalf("AnyOf ToSQL: %v", err)
	}
	inSQL, inArgs, err := pg.Default.Select(squill.NewUnqualifiedField[int64]("id")).From(tbl).
		Where(env.In(vals...)).ToSQL()
	if err != nil {
		t.Fatalf("In ToSQL: %v", err)
	}
	if len(anyArgs) != 1 {
		t.Errorf("AnyOf args = %#v, want 1", anyArgs)
	}
	if len(inArgs) != len(vals) {
		t.Errorf("In args = %#v, want %d", inArgs, len(vals))
	}
	if anySQL == inSQL {
		t.Errorf("AnyOf and In rendered the same SQL: %s", anySQL)
	}
}
