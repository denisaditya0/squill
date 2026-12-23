package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

func TestSubqueryAsRendersScopedFields(t *testing.T) {
	d := squill.SubqueryAs(pg.Default.Select(usersID, usersName).From(users), "d")
	check(t, "derived field",
		pg.Default.Select(d.Field[string]("name")).From(d),
		`SELECT "d"."name" FROM (SELECT "users"."id", "users"."name" FROM "users") AS "d"`, nil)

	check(t, "derived alias mysql",
		mysql.Default.Select(d.Field[string]("name")).From(d),
		"SELECT `d`.`name` FROM (SELECT `users`.`id`, `users`.`name` FROM `users`) AS `d`", nil)

	// Oracle renders a table alias without AS (FeatureTableAliasAS emulated).
	check(t, "derived alias oracle",
		oracle.Default.Select(d.Field[string]("name")).From(d),
		`SELECT "d"."name" FROM (SELECT "users"."id", "users"."name" FROM "users") "d"`, nil)
}

func TestSubqueryAsValidatesProjectionNames(t *testing.T) {
	d := squill.SubqueryAs(pg.Default.Select(usersID, squill.CountStar()).From(users), "d")
	_, _, err := pg.Default.Select(d.Field[int64]("count")).From(d).ToSQL()
	if err == nil {
		t.Fatal("expected an unknown projected column to fail closed")
	}
	if !strings.Contains(err.Error(), `has no output column "count"`) || !strings.Contains(err.Error(), "available: id") {
		t.Errorf("error = %v, want the unknown-name message with available names", err)
	}

	// An opaque subquery cannot be validated: the handle still qualifies.
	raw := squill.SubqueryAs(squill.Raw("SELECT 1 AS one"), "r")
	check(t, "opaque derived",
		pg.Default.Select(raw.Field[int64]("anything")).From(raw),
		`SELECT "r"."anything" FROM (SELECT 1 AS one) AS "r"`, nil)

	// Empty alias is a render error, not invalid SQL.
	bad := squill.SubqueryAs(pg.Default.Select(usersID).From(users), "")
	expectErrContains(t, "empty alias", pg.Default.Select(bad.Field[int64]("id")).From(bad), "non-empty alias")
	expectErrContains(t, "empty derived name", pg.Default.Select(d.Field[int64]("")).From(d), "non-empty column name")
	expectErrContains(t, "empty opaque derived name", pg.Default.Select(raw.Field[int64]("")).From(raw), "non-empty column name")

	if got := d.Alias(); got != "d" {
		t.Errorf("Alias() = %q, want d", got)
	}
	var nilDerived *squill.DerivedTable
	expectErrContains(t, "nil derived field", pg.Default.Select(nilDerived.Field[int64]("id")), "nil derived table")
	expectErrContains(t, "nil derived source", pg.Default.Select(usersID).From(nilDerived), "nil derived table")
	if nilDerived.Alias() != "" {
		t.Error("nil DerivedTable Alias must be empty")
	}
}

func TestDerivedTableJoinIsUnambiguous(t *testing.T) {
	a := squill.SubqueryAs(pg.Default.Select(usersID, usersName).From(users), "a")
	b := squill.SubqueryAs(pg.Default.Select(usersID, usersEmail).From(users), "b")
	sql, _, err := pg.Default.Select(a.Field[int64]("id"), b.Field[string]("email")).
		From(a).InnerJoin(b, a.Field[int64]("id").EqField(b.Field[int64]("id"))).ToSQL()
	if err != nil {
		t.Fatalf("derived join: %v", err)
	}
	for _, want := range []string{
		`SELECT "a"."id", "b"."email"`,
		`FROM (SELECT "users"."id", "users"."name" FROM "users") AS "a"`,
		`INNER JOIN (SELECT "users"."id", "users"."email" FROM "users") AS "b"`,
		`ON "a"."id" = "b"."id"`,
	} {
		if !strings.Contains(sql, want) {
			t.Errorf("derived join missing %q:\n%s", want, sql)
		}
	}

	// Same-named columns stay distinguishable through the handles.
	both, _, err := pg.Default.Select(a.Field[int64]("id"), b.Field[int64]("id")).From(a).ToSQL()
	if err != nil {
		t.Fatalf("same-named columns: %v", err)
	}
	if !strings.Contains(both, `"a"."id", "b"."id"`) {
		t.Errorf("same-named columns rendered ambiguously: %s", both)
	}
}

func TestCTEField(t *testing.T) {
	pgDB := squill.New(squill.Postgres)

	// Declared column list wins over the query projection.
	declared := pgDB.With("c", pgDB.Select(usersID).From(users)).Columns("uid")
	check(t, "cte declared only",
		pgDB.Select(declared.Field[int64]("uid")).From(declared.Ref()),
		`SELECT "c"."uid" FROM "c"`, nil)
	if _, _, err := pgDB.Select(declared.Field[int64]("id")).From(declared.Ref()).ToSQL(); err == nil ||
		!strings.Contains(err.Error(), "available: uid") {
		t.Errorf("declared CTE of an unknown name = %v, want available: uid", err)
	}

	// Without Columns the CTE query's projection is used, including As aliases.
	derived := pgDB.With("c2", pgDB.Select(usersID, squill.As(usersName, "nm")).From(users))
	check(t, "cte derived name",
		pgDB.Select(derived.Field[string]("nm")).From(derived.Ref()),
		`SELECT "c2"."nm" FROM "c2"`, nil)
	if _, _, err := pgDB.Select(derived.Field[string]("name")).From(derived.Ref()).ToSQL(); err == nil ||
		!strings.Contains(err.Error(), "available: id, nm") {
		t.Errorf("derived CTE of an unknown name = %v, want available: id, nm", err)
	}

	// An opaque CTE body is unchecked.
	opaque := pgDB.With("c3", squill.Raw("SELECT 1 AS x"))
	check(t, "cte opaque",
		pgDB.Select(opaque.Field[int64]("whatever")).From(opaque.Ref()),
		`SELECT "c3"."whatever" FROM "c3"`, nil)
}
