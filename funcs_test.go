package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestGenericFunc(t *testing.T) {
	check(t, "func with field arg", pg.Default.
		Select(squill.Func[int64]("char_length", usersName)).From(users).
		Where(squill.Func[int64]("char_length", usersName).Gt(int64(3))),
		`SELECT char_length("users"."name") FROM "users" WHERE char_length("users"."name") > $1`,
		[]any{int64(3)})

	// Non-Expr arguments are bound as parameters; strings are values.
	check(t, "func args bound", pg.Default.
		Select(squill.Func[string]("coalesce", squill.Raw("NULL"), "fallback"), squill.Func[string]("pg_catalog.lower", usersName)).
		From(users),
		`SELECT coalesce(NULL, $1), pg_catalog.lower("users"."name") FROM "users"`,
		[]any{"fallback"})

	check(t, "func mysql placeholder", mysql.Default.
		Select(squill.Func[int64]("length", usersName)).From(users).
		Where(squill.Func[int64]("length", usersName).Gte(int64(2))),
		"SELECT length(`users`.`name`) FROM `users` WHERE length(`users`.`name`) >= ?",
		[]any{int64(2)})

	_, _, err := pg.Default.Select(squill.Func[int64]("abs; DROP TABLE users")).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "invalid function name") {
		t.Fatalf("expected invalid function name error, got %v", err)
	}
}

func TestNowPerDialect(t *testing.T) {
	check(t, "pg now", pg.Default.Select(pg.Now()), `SELECT now()`, nil)
	check(t, "mysql now", mysql.Default.Select(mysql.Now()), "SELECT NOW()", nil)
	check(t, "sqlite now", sqlite.Default.Select(sqlite.Now()), `SELECT CURRENT_TIMESTAMP`, nil)
	check(t, "oracle now", oracle.Default.Select(oracle.Now()), `SELECT SYSTIMESTAMP`, nil)
	check(t, "oracle v11 now", oracle.V11.Select(oracle.Now()), `SELECT SYSTIMESTAMP`, nil)
}

func TestKeywordErrors(t *testing.T) {
	_, _, err := pg.Default.Select(squill.Keyword[int64]("1); DROP TABLE x")).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "invalid keyword") {
		t.Fatalf("expected invalid keyword error, got %v", err)
	}
}

func TestCast(t *testing.T) {
	check(t, "cast numeric", pg.Default.
		Select(squill.Cast[float64](ordersTotal, "numeric(10,2)")).From(orders),
		`SELECT CAST("orders"."total" AS numeric(10,2)) FROM "orders"`, nil)

	check(t, "cast multiword", squill.New(squill.Oracle12).
		Select(squill.Cast[string](usersName, "character varying(20)")).From(users),
		`SELECT CAST("users"."name" AS character varying(20)) FROM "users"`, nil)

	for _, bad := range []string{"numeric(10,2); DROP TABLE users", "int;--", "varchar(50) OR 1=1", ""} {
		_, _, err := pg.Default.Select(squill.Cast[int64](ordersTotal, bad)).ToSQL()
		if err == nil || !strings.Contains(err.Error(), "invalid SQL type") {
			t.Errorf("Cast type %q: expected invalid SQL type error, got %v", bad, err)
		}
	}
}

func TestCuratedScalarWrappers(t *testing.T) {
	check(t, "string/numeric helpers",
		pg.Default.Select(
			squill.Lower(usersName),
			squill.Upper(usersName),
			squill.Substr(usersName, 1, 3),
			squill.Coalesce(usersName, "anon"),
			squill.NullIf(usersName, ""),
		).From(users),
		`SELECT LOWER("users"."name"), UPPER("users"."name"), SUBSTR("users"."name", $1, $2), COALESCE("users"."name", $3), NULLIF("users"."name", $4) FROM "users"`,
		[]any{int64(1), int64(3), "anon", ""})

	check(t, "round/abs",
		pg.Default.Select(
			squill.Round(ordersTotal, 2),
			squill.Abs(ordersTotal),
			squill.Round(ordersTotal),
		).From(orders),
		`SELECT ROUND("orders"."total", $1), ABS("orders"."total"), ROUND("orders"."total") FROM "orders"`,
		[]any{int64(2)})

	// Coalesce with an expression rest argument keeps it as an expression.
	check(t, "coalesce expr rest",
		pg.Default.Select(squill.Coalesce(usersName, squill.Lower(squill.RawValue[string](`"users"."name"`)))).From(users),
		`SELECT COALESCE("users"."name", LOWER("users"."name")) FROM "users"`, nil)
}

func TestAggregates(t *testing.T) {
	q := func(d squill.Dialect) query {
		return squill.New(d).
			Select(
				usersActive,
				squill.CountStar(),
				squill.Count(usersID),
				squill.CountDistinct(ordersUserID),
				squill.Sum(ordersTotal),
				squill.Avg(squill.Cast[float64](ordersTotal, "float8")),
				squill.Min(ordersTotal),
				squill.Max(ordersTotal),
			).
			From(orders).
			InnerJoin(users, ordersUserID.EqField(usersID)).
			GroupBy(usersActive).
			Having(
				squill.CountStar().Gt(int64(5)),
				squill.Sum(ordersTotal).Gte(int64(1000)),
			)
	}

	check(t, "aggregates pg", q(squill.Postgres),
		`SELECT "users"."active", COUNT(*), COUNT("users"."id"), COUNT(DISTINCT "orders"."user_id"), SUM("orders"."total"), AVG(CAST("orders"."total" AS float8)), MIN("orders"."total"), MAX("orders"."total") FROM "orders" INNER JOIN "users" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" HAVING COUNT(*) > $1 AND SUM("orders"."total") >= $2`,
		[]any{int64(5), int64(1000)})

	check(t, "aggregates mysql", q(squill.MySQL),
		"SELECT `users`.`active`, COUNT(*), COUNT(`users`.`id`), COUNT(DISTINCT `orders`.`user_id`), SUM(`orders`.`total`), AVG(CAST(`orders`.`total` AS float8)), MIN(`orders`.`total`), MAX(`orders`.`total`) FROM `orders` INNER JOIN `users` ON `orders`.`user_id` = `users`.`id` GROUP BY `users`.`active` HAVING COUNT(*) > ? AND SUM(`orders`.`total`) >= ?",
		[]any{int64(5), int64(1000)})

	check(t, "aggregates oracle", squill.New(squill.Oracle11).
		Select(squill.CountStar()).From(users).Having(squill.CountStar().Gt(int64(1))),
		`SELECT COUNT(*) FROM "users" HAVING COUNT(*) > :1`,
		[]any{int64(1)})
}
