package squill_test

import (
	"errors"
	"reflect"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

type query interface {
	ToSQL() (string, []any, error)
}

type factory struct {
	name string
	db   *squill.DB
}

func factories() []factory {
	return []factory{
		{"postgres", squill.New(squill.Postgres)},
		{"mysql", squill.New(squill.MySQL)},
		{"sqlite", squill.New(squill.SQLite)},
		{"oracle12", squill.New(squill.Oracle12)},
		{"oracle11", squill.New(squill.Oracle11)},
	}
}

func check(t *testing.T, name string, q query, wantSQL string, wantArgs []any) {
	t.Helper()
	got, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", name, err)
	}
	if got != wantSQL {
		t.Errorf("%s: SQL mismatch\n got: %s\nwant: %s", name, got, wantSQL)
	}
	if len(wantArgs) == 0 && len(args) == 0 {
		return
	}
	if !reflect.DeepEqual(args, wantArgs) {
		t.Errorf("%s: args mismatch\n got: %#v\nwant: %#v", name, args, wantArgs)
	}
}

func checkErr(t *testing.T, name string, q query, wantUnsupported squill.Feature) {
	t.Helper()
	got, args, err := q.ToSQL()
	if err == nil {
		t.Fatalf("%s: expected error, got SQL %q args %#v", name, got, args)
	}
	var ue *squill.UnsupportedError
	if !errors.As(err, &ue) {
		t.Fatalf("%s: expected *UnsupportedError, got %T: %v", name, err, err)
	}
	if ue.Feature != wantUnsupported {
		t.Errorf("%s: feature = %q, want %q", name, ue.Feature, wantUnsupported)
	}
}

// Shared schema (in real code this is generated).
var (
	users       = squill.T("users")
	orders      = squill.T("orders")
	usersID     = squill.NewField[int64](users, "id")
	usersName   = squill.NewField[string](users, "name")
	usersEmail  = squill.NewField[string](users, "email")
	usersActive = squill.NewField[bool](users, "active")

	ordersID     = squill.NewField[int64](orders, "id")
	ordersUserID = squill.NewField[int64](orders, "user_id")
	ordersTotal  = squill.NewField[int64](orders, "total")
)

func sampleQuery(f *squill.DB) *squill.SelectBuilder {
	return f.Select(usersID, usersName, ordersTotal).
		From(users).
		LeftJoin(orders, ordersUserID.EqField(usersID)).
		Where(usersActive.Eq(true), usersName.ILike("%bob%")).
		OrderBy(squill.Desc(ordersTotal).NullsLast()).
		Limit(10).Offset(20)
}

func TestSelectAcrossDialects(t *testing.T) {
	args := []any{true, "%bob%"}

	pgSQL := `SELECT "users"."id", "users"."name", "orders"."total" FROM "users" LEFT JOIN "orders" ON "orders"."user_id" = "users"."id" WHERE "users"."active" = $1 AND "users"."name" ILIKE $2 ORDER BY "orders"."total" DESC NULLS LAST LIMIT 10 OFFSET 20`
	mysqlSQL := "SELECT `users`.`id`, `users`.`name`, `orders`.`total` FROM `users` LEFT JOIN `orders` ON `orders`.`user_id` = `users`.`id` WHERE `users`.`active` = ? AND LOWER(`users`.`name`) LIKE LOWER(?) ORDER BY (`orders`.`total`) IS NULL, `orders`.`total` DESC LIMIT 10 OFFSET 20"
	sqliteSQL := `SELECT "users"."id", "users"."name", "orders"."total" FROM "users" LEFT JOIN "orders" ON "orders"."user_id" = "users"."id" WHERE "users"."active" = ? AND LOWER("users"."name") LIKE LOWER(?) ORDER BY "orders"."total" DESC NULLS LAST LIMIT 10 OFFSET 20`
	oracleCore := `SELECT "users"."id", "users"."name", "orders"."total" FROM "users" LEFT JOIN "orders" ON "orders"."user_id" = "users"."id" WHERE "users"."active" = :1 AND LOWER("users"."name") LIKE LOWER(:2) ORDER BY "orders"."total" DESC NULLS LAST`
	oracle12SQL := oracleCore + ` OFFSET 20 ROWS FETCH NEXT 10 ROWS ONLY`
	oracle11SQL := `SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (` + oracleCore + `) sqlb_w WHERE ROWNUM <= 30) WHERE sqlb_rn > 20`

	cases := []struct {
		dialect squill.Dialect
		wantSQL string
	}{
		{squill.Postgres, pgSQL},
		{squill.MySQL, mysqlSQL},
		{squill.SQLite, sqliteSQL},
		{squill.Oracle12, oracle12SQL},
		{squill.Oracle11, oracle11SQL},
	}
	for _, tc := range cases {
		t.Run(tc.dialect.Name(), func(t *testing.T) {
			check(t, tc.dialect.Name(), sampleQuery(squill.New(tc.dialect)), tc.wantSQL, args)
		})
	}
}

func TestPaginationPerDialect(t *testing.T) {
	base := func(d squill.Dialect) *squill.DB { return squill.New(d) }

	type tc struct {
		name    string
		build   func(d squill.Dialect) query
		wantSQL func(core string) string
		dialect squill.Dialect
	}
	cases := []tc{
		{"pg limit", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Limit(5) },
			func(c string) string { return c + " LIMIT 5" }, squill.Postgres},
		{"pg offset only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Offset(5) },
			func(c string) string { return c + " OFFSET 5" }, squill.Postgres},
		{"mysql offset only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Offset(5) },
			func(c string) string { return c + " LIMIT 18446744073709551615 OFFSET 5" }, squill.MySQL},
		{"sqlite offset only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Offset(5) },
			func(c string) string { return c + " LIMIT -1 OFFSET 5" }, squill.SQLite},
		{"oracle12 limit only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Limit(5) },
			func(c string) string { return c + " FETCH FIRST 5 ROWS ONLY" }, squill.Oracle12},
		{"oracle12 offset only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Offset(5) },
			func(c string) string { return c + " OFFSET 5 ROWS" }, squill.Oracle12},
		{"oracle11 limit only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Limit(5) },
			func(c string) string { return `SELECT * FROM (` + c + `) sqlb_w WHERE ROWNUM <= 5` }, squill.Oracle11},
		{"oracle11 offset only", func(d squill.Dialect) query { return base(d).Select(usersID).From(users).Offset(5) },
			func(c string) string {
				return `SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (` + c + `) sqlb_w) WHERE sqlb_rn > 5`
			}, squill.Oracle11},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			core, _, err := base(c.dialect).Select(usersID).From(users).ToSQL()
			if err != nil {
				t.Fatal(err)
			}
			check(t, c.name, c.build(c.dialect), c.wantSQL(core), nil)
		})
	}
}

func TestTableAliasQuoting(t *testing.T) {
	u := users.As("u")
	uName := squill.NewField[string](u, "name")

	check(t, "pg alias", pg.Select(uName).From(u),
		`SELECT "u"."name" FROM "users" AS "u"`, nil)
	check(t, "oracle alias", oracle.Default.Select(uName).From(u),
		`SELECT "u"."name" FROM "users" "u"`, nil)
}

func TestSubqueryPlaceholderContinuity(t *testing.T) {
	f := squill.New(squill.Postgres)
	sub := f.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(50)))
	q := f.Select(usersID).From(users).
		Where(usersName.ILike("%a%"), usersID.InQuery(sub), usersActive.Eq(true))

	check(t, "nested in", q,
		`SELECT "users"."id" FROM "users" WHERE "users"."name" ILIKE $1 AND "users"."id" IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > $2) AND "users"."active" = $3`,
		[]any{"%a%", int64(50), true})
}

func TestNestedPaginationInSubquery(t *testing.T) {
	f := squill.New(squill.Oracle11)
	sub := f.Select(ordersUserID).From(orders).Limit(5)
	q := f.Select(usersID).From(users).Where(usersID.InQuery(sub))

	check(t, "oracle11 nested limit", q,
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT * FROM (SELECT "orders"."user_id" FROM "orders") sqlb_w WHERE ROWNUM <= 5)`,
		nil)
}

func TestSubqueryInFrom(t *testing.T) {
	sub := pg.Select(ordersUserID).From(orders)
	check(t, "pg from subquery", pg.Select(squill.Raw("x.user_id")).From(squill.Subquery(sub, "x")),
		`SELECT x.user_id FROM (SELECT "orders"."user_id" FROM "orders") AS "x"`, nil)

	subO := oracle.Default.Select(ordersUserID).From(orders)
	check(t, "oracle from subquery", oracle.Default.Select(squill.Raw("x.user_id")).From(squill.Subquery(subO, "x")),
		`SELECT x.user_id FROM (SELECT "orders"."user_id" FROM "orders") "x"`, nil)
}

func TestExists(t *testing.T) {
	f := squill.New(squill.Postgres)
	sub := f.Select(squill.Raw("1")).From(orders).
		Where(ordersUserID.EqField(usersID), ordersTotal.Gt(int64(100)))
	q := f.Select(usersID).From(users).Where(squill.Exists(sub))

	check(t, "exists", q,
		`SELECT "users"."id" FROM "users" WHERE EXISTS (SELECT 1 FROM "orders" WHERE "orders"."user_id" = "users"."id" AND "orders"."total" > $1)`,
		[]any{int64(100)})
}

func TestDynamicConditions(t *testing.T) {
	f := squill.New(squill.Postgres)

	// nil conditions are dropped; all-nil means no WHERE at all.
	q := f.Select(usersID).From(users).Where(squill.And(usersActive.Eq(true), nil, squill.Or()))
	check(t, "nil-skipping", q,
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1`, []any{true})

	q2 := f.Select(usersID).From(users).Where(squill.And(nil, nil))
	check(t, "all nil", q2, `SELECT "users"."id" FROM "users"`, nil)

	// Nested Or inside And gets parentheses.
	q3 := f.Select(usersID).From(users).Where(squill.And(
		squill.Or(usersActive.Eq(true), usersName.Eq("x")),
		usersEmail.IsNotNull(),
	))
	check(t, "nested or", q3,
		`SELECT "users"."id" FROM "users" WHERE ("users"."active" = $1 OR "users"."name" = $2) AND "users"."email" IS NOT NULL`,
		[]any{true, "x"})
}

func TestInVariants(t *testing.T) {
	f := squill.New(squill.Postgres)
	check(t, "in", f.Select(usersID).From(users).Where(usersID.In(int64(1), int64(2))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN ($1, $2)`, []any{int64(1), int64(2)})
	check(t, "empty in", f.Select(usersID).From(users).Where(usersID.In()),
		`SELECT "users"."id" FROM "users" WHERE 1 = 0`, nil)
	check(t, "empty not in", f.Select(usersID).From(users).Where(usersName.NotIn()),
		`SELECT "users"."id" FROM "users" WHERE 1 = 1`, nil)
}

func TestCTE(t *testing.T) {
	pgDB := pg.Default
	active := pgDB.With("active_users",
		pgDB.Select(usersID, usersName).From(users).Where(usersActive.Eq(true)))

	au := active.Ref()
	auName := squill.NewField[string](au, "name")
	q := pgDB.Select(auName).From(au).Where(auName.Ne("x")).With(active)

	check(t, "pg cte", q,
		`WITH "active_users" AS (SELECT "users"."id", "users"."name" FROM "users" WHERE "users"."active" = $1) SELECT "active_users"."name" FROM "active_users" WHERE "active_users"."name" <> $2`,
		[]any{true, "x"})

	// CTE with explicit column list, rendered for Oracle (no AS for aliases).
	oc := oracle.Default
	octe := oc.With("active_users", oc.Select(usersID, usersName).From(users).Where(usersActive.Eq(true))).Columns("id", "name")
	check(t, "oracle cte", oc.Select(squill.Raw("name")).From(octe.Ref()).With(octe),
		`WITH "active_users" ("id", "name") AS (SELECT "users"."id", "users"."name" FROM "users" WHERE "users"."active" = :1) SELECT name FROM "active_users"`,
		[]any{true})
}

func TestRecursiveCTE(t *testing.T) {
	nums := squill.T("nums")
	n := squill.NewField[int64](nums, "n")

	build := func(f *squill.DB) query {
		anchor := f.Select(squill.Raw("1 AS n"))
		step := f.Select(squill.Raw("n + 1")).From(nums).Where(squill.Raw("n < ?", int64(10)))
		cte := f.WithRecursive("nums", f.UnionAll(anchor, step)).Columns("n")
		return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
	}

	check(t, "pg recursive", build(squill.New(squill.Postgres)),
		`WITH RECURSIVE "nums" ("n") AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < $1) SELECT n FROM "nums"`,
		[]any{int64(10)})

	check(t, "mysql recursive", build(squill.New(squill.MySQL)),
		"WITH RECURSIVE `nums` (`n`) AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM `nums` WHERE n < ?) SELECT n FROM `nums`",
		[]any{int64(10)})

	// Oracle omits the RECURSIVE keyword.
	check(t, "oracle recursive", build(squill.New(squill.Oracle12)),
		`WITH "nums" ("n") AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < :1) SELECT n FROM "nums"`,
		[]any{int64(10)})
	_ = n
}

func TestInsert(t *testing.T) {
	check(t, "pg insert returning", pg.Default.InsertInto(users).
		Columns("name", "email").
		Values("bob", "bob@example.com").
		Values("ann", nil).
		Returning(usersID),
		`INSERT INTO "users" ("name", "email") VALUES ($1, $2), ($3, $4) RETURNING "id"`,
		[]any{"bob", "bob@example.com", "ann", nil})

	check(t, "sqlite insert returning", sqlite.Default.InsertInto(users).
		Columns("name").Values("bob").Returning(usersID),
		`INSERT INTO "users" ("name") VALUES (?) RETURNING "id"`,
		[]any{"bob"})

	check(t, "oracle insert", oracle.Default.InsertInto(users).
		Columns("name").Values("bob"),
		`INSERT INTO "users" ("name") VALUES (:1)`,
		[]any{"bob"})

	check(t, "mysql insert", mysql.Default.InsertInto(users).
		Columns("name", "active").Values("bob", true),
		"INSERT INTO `users` (`name`, `active`) VALUES (?, ?)",
		[]any{"bob", true})

	checkErr(t, "mysql returning", mysql.Default.InsertInto(users).
		Columns("name").Values("bob").Returning(usersID), squill.FeatureReturning)

	checkErr(t, "oracle returning", oracle.Default.InsertInto(users).
		Columns("name").Values("bob").Returning(usersID), squill.FeatureReturning)
}

func TestUpdate(t *testing.T) {
	check(t, "pg update", pg.Default.Update(users).
		Set("name", "bob").Set("active", true).
		Where(usersID.Eq(int64(7))).
		Returning(usersName),
		`UPDATE "users" SET "name" = $1, "active" = $2 WHERE "users"."id" = $3 RETURNING "name"`,
		[]any{"bob", true, int64(7)})

	check(t, "mysql update raw expr", mysql.Default.Update(users).
		Set("name", "bob").
		Set("visits", squill.Raw("visits + ?", 1)).
		Where(usersID.Eq(int64(7))),
		"UPDATE `users` SET `name` = ?, `visits` = visits + ? WHERE `users`.`id` = ?",
		[]any{"bob", 1, int64(7)})
}

func TestDelete(t *testing.T) {
	check(t, "pg delete", pg.Default.DeleteFrom(users).Where(usersActive.Eq(false)),
		`DELETE FROM "users" WHERE "users"."active" = $1`, []any{false})

	check(t, "oracle delete", oracle.V11.DeleteFrom(users).Where(usersID.Eq(int64(3))),
		`DELETE FROM "users" WHERE "users"."id" = :1`, []any{int64(3)})
}

func TestSelectClauses(t *testing.T) {
	q := pg.Default.Select(usersActive, squill.As(squill.Raw("count(*)"), "n")).
		Distinct().
		From(users).
		GroupBy(usersActive).
		Having(squill.Raw("count(*) > ?", 1)).
		OrderBy(squill.Asc(squill.Raw(`"n"`)))

	check(t, "clauses", q,
		`SELECT DISTINCT "users"."active", count(*) AS "n" FROM "users" GROUP BY "users"."active" HAVING count(*) > $1 ORDER BY "n" ASC`,
		[]any{1})
}

func TestRawPlaceholder(t *testing.T) {
	// ?? is a literal question mark (e.g. JSONB ? operator).
	check(t, "pg raw", pg.Default.Select(usersID).From(users).Where(squill.Raw("meta->'k' ?? ?", "v")),
		`SELECT "users"."id" FROM "users" WHERE meta->'k' ? $1`, []any{"v"})

	// Argument count mismatch is reported.
	_, _, err := pg.Default.Select(squill.Raw("a = ? AND b = ?", 1)).ToSQL()
	if err == nil {
		t.Fatal("expected error for missing Raw arg")
	}
	_, _, err = pg.Default.Select(squill.Raw("a = ?", 1, 2)).ToSQL()
	if err == nil {
		t.Fatal("expected error for extra Raw args")
	}
}

func TestUnsupportedJoins(t *testing.T) {
	f := squill.New(squill.MySQL)
	checkErr(t, "mysql full join", f.Select(usersID).From(users).FullJoin(orders, ordersUserID.EqField(usersID)), squill.FeatureFullJoin)

	// RIGHT JOIN is supported on MySQL.
	check(t, "mysql right join", f.Select(usersID).From(users).RightJoin(orders, ordersUserID.EqField(usersID)),
		"SELECT `users`.`id` FROM `users` RIGHT JOIN `orders` ON `orders`.`user_id` = `users`.`id`", nil)

	// FULL OUTER JOIN works on PG/SQLite/Oracle.
	check(t, "pg full join", pg.Default.Select(usersID).From(users).FullJoin(orders, ordersUserID.EqField(usersID)),
		`SELECT "users"."id" FROM "users" FULL OUTER JOIN "orders" ON "orders"."user_id" = "users"."id"`, nil)
}

func TestFactoryIndependence(t *testing.T) {
	// A query built with one factory can be embedded into another factory's
	// query: the AST is dialect-neutral, the outer factory decides rendering.
	sub := mysql.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(5)))
	_, _, err := sub.ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	q := pg.Default.Select(usersID).From(users).Where(usersID.InQuery(squill.New(squill.Postgres).Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(5)))))
	check(t, "embed across factories", q,
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > $1)`,
		[]any{int64(5)})

	// Same AST rendered by two dialects gives each dialect's syntax.
	g := func(d squill.Dialect) string {
		s, _, err := squill.New(d).Select(usersID).From(users).Where(usersID.In(int64(1), int64(2))).ToSQL()
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	if a, b := g(squill.Postgres), g(squill.Oracle11); a != `SELECT "users"."id" FROM "users" WHERE "users"."id" IN ($1, $2)` ||
		b != `SELECT "users"."id" FROM "users" WHERE "users"."id" IN (:1, :2)` {
		t.Errorf("unexpected renders:\n%s\n%s", a, b)
	}
}
