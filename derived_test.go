package squill_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

func TestSubqueryAsRendersScopedFields(t *testing.T) {
	pgD := squill.SubqueryAs(pg.Default.Select(usersID, usersName).From(users), "d")
	check(t, "derived field",
		pg.Default.Select(pgD.Field[string]("name")).From(pgD),
		`SELECT "d"."name" FROM (SELECT "users"."id", "users"."name" FROM "users") AS "d"`, nil)

	myD := squill.SubqueryAs(mysql.Default.Select(usersID, usersName).From(users), "d")
	check(t, "derived alias mysql",
		mysql.Default.Select(myD.Field[string]("name")).From(myD),
		"SELECT `d`.`name` FROM (SELECT `users`.`id`, `users`.`name` FROM `users`) AS `d`", nil)

	// Oracle renders a table alias without AS (FeatureTableAliasAS emulated).
	orD := squill.SubqueryAs(oracle.Default.Select(usersID, usersName).From(users), "d")
	check(t, "derived alias oracle",
		oracle.Default.Select(orD.Field[string]("name")).From(orD),
		`SELECT "d"."name" FROM (SELECT "users"."id", "users"."name" FROM "users") "d"`, nil)

	// Mixing a PostgreSQL subquery into another dialect's outer query fails
	// closed before SQL is returned.
	_, _, err := mysql.Default.Select(pgD.Field[string]("name")).From(pgD).ToSQL()
	var de *squill.DialectMismatchError
	if !errors.As(err, &de) || de.Helper != "nested statement" {
		t.Errorf("mixed derived-table error = %v, want nested-statement DialectMismatchError", err)
	}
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

func TestScopedFieldsRawProjections(t *testing.T) {
	tbl := squill.T("t")
	pgDB := squill.New(squill.Postgres)

	// Plain identifier string projections are named, so the handle validates.
	d := squill.SubqueryAs(pgDB.Select("a", "b").From(tbl), "d")
	check(t, "raw identifier projection",
		pgDB.Select(d.Field[string]("a")).From(d),
		`SELECT "d"."a" FROM (SELECT a, b FROM "t") AS "d"`, nil)
	expectErrContains(t, "raw identifier unknown",
		pgDB.Select(d.Field[string]("c")).From(d), "available: a, b")

	// expr AS alias and qualified/quoted identifiers.
	aliased := squill.SubqueryAs(pgDB.Select("count(*) AS total", "t.x", `"my col"`, `"t"."other col"`).From(tbl), "a")
	check(t, "raw alias",
		pgDB.Select(aliased.Field[int64]("total")).From(aliased),
		`SELECT "a"."total" FROM (SELECT count(*) AS total, t.x, "my col", "t"."other col" FROM "t") AS "a"`, nil)
	check(t, "raw qualified tail",
		pgDB.Select(aliased.Field[int64]("x")).From(aliased),
		`SELECT "a"."x" FROM (SELECT count(*) AS total, t.x, "my col", "t"."other col" FROM "t") AS "a"`, nil)
	check(t, "raw quoted identifier",
		pgDB.Select(aliased.Field[string]("my col"), aliased.Field[string]("other col")).From(aliased),
		`SELECT "a"."my col", "a"."other col" FROM (SELECT count(*) AS total, t.x, "my col", "t"."other col" FROM "t") AS "a"`, nil)

	// A parenthesised expression with AS is named; CAST(x AS type) inside
	// parentheses is not mistaken for an alias.
	paren := squill.SubqueryAs(pgDB.Select("(a + b) AS sum_ab").From(tbl), "p")
	check(t, "paren alias",
		pgDB.Select(paren.Field[int64]("sum_ab")).From(paren),
		`SELECT "p"."sum_ab" FROM (SELECT (a + b) AS sum_ab FROM "t") AS "p"`, nil)

	// An unaliased complex expression has no name: the handle stays unchecked
	// rather than reporting a closed world with "available: none".
	complexQ := squill.SubqueryAs(pgDB.Select("count(*)").From(tbl), "n")
	check(t, "unnamed complex projection",
		pgDB.Select(complexQ.Field[int64]("anything")).From(complexQ),
		`SELECT "n"."anything" FROM (SELECT count(*) FROM "t") AS "n"`, nil)
	castQ := squill.SubqueryAs(pgDB.Select("CAST(a AS int)").From(tbl), "c")
	check(t, "cast projection is unnamed",
		pgDB.Select(castQ.Field[int64]("a")).From(castQ),
		`SELECT "c"."a" FROM (SELECT CAST(a AS int) FROM "t") AS "c"`, nil)

	// Mixed raw and typed projections combine both names.
	mixed := squill.SubqueryAs(pgDB.Select("a", usersName).From(users), "m")
	check(t, "mixed raw and typed",
		pgDB.Select(mixed.Field[string]("a")).From(mixed),
		`SELECT "m"."a" FROM (SELECT a, "users"."name" FROM "users") AS "m"`, nil)
	expectErrContains(t, "mixed unknown", pgDB.Select(mixed.Field[string]("z")).From(mixed), "available: a, name")

	// CTE.Field uses the same projection naming for a raw select body.
	cte := pgDB.With("cw", pgDB.Select("a", "b").From(tbl))
	check(t, "cte raw projection",
		pgDB.Select(cte.Field[string]("a")).From(cte.Ref()),
		`SELECT "cw"."a" FROM "cw"`, nil)
	expectErrContains(t, "cte raw unknown",
		pgDB.Select(cte.Field[string]("z")).From(cte.Ref()), "available: a, b")
}
