package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestGroupingSetsRollupCube(t *testing.T) {
	check(t, "rollup pg", pg.Default.
		Select(usersActive, squill.CountStar()).From(users).
		GroupBy(usersActive).Rollup(usersID),
		`SELECT "users"."active", COUNT(*) FROM "users" GROUP BY "users"."active", ROLLUP ("users"."id")`, nil)

	check(t, "rollup mysql", mysql.Default.
		Select(usersActive, squill.CountStar()).From(users).
		GroupBy(usersActive).Rollup(usersID),
		"SELECT `users`.`active`, COUNT(*) FROM `users` GROUP BY `users`.`active`, ROLLUP (`users`.`id`)", nil)

	check(t, "rollup oracle", oracle.Default.
		Select(usersActive, squill.CountStar()).From(users).
		GroupBy(usersActive).Rollup(usersID),
		`SELECT "users"."active", COUNT(*) FROM "users" GROUP BY "users"."active", ROLLUP ("users"."id")`, nil)

	checkErr(t, "rollup sqlite unsupported", sqlite.Default.
		Select(usersActive).From(users).GroupBy(usersActive).Rollup(usersID), squill.FeatureRollup)

	check(t, "cube pg", pg.Default.
		Select(usersActive).From(users).
		GroupBy(usersActive).Cube(usersID, usersName),
		`SELECT "users"."active" FROM "users" GROUP BY "users"."active", CUBE ("users"."id", "users"."name")`, nil)

	checkErr(t, "cube mysql unsupported", mysql.Default.
		Select(usersActive).From(users).Cube(usersID), squill.FeatureCube)
	checkErr(t, "cube sqlite unsupported", sqlite.Default.
		Select(usersActive).From(users).Cube(usersID), squill.FeatureCube)

	check(t, "grouping sets oracle", oracle.Default.
		Select(usersActive).From(users).
		GroupBy(usersActive).
		GroupingSets([]any{usersActive, usersID}, []any{usersActive}, []any{}),
		`SELECT "users"."active" FROM "users" GROUP BY "users"."active", GROUPING SETS (("users"."active", "users"."id"), ("users"."active"), ())`, nil)

	checkErr(t, "grouping sets mysql unsupported", mysql.Default.
		Select(usersActive).From(users).GroupingSets([]any{usersActive}), squill.FeatureGroupingSets)
	checkErr(t, "grouping sets sqlite unsupported", sqlite.Default.
		Select(usersActive).From(users).GroupingSets([]any{usersActive}), squill.FeatureGroupingSets)

	expectErrContains(t, "empty rollup", pg.Default.Select(usersID).From(users).Rollup(), "Rollup requires at least one expression")
	expectErrContains(t, "empty cube", pg.Default.Select(usersID).From(users).Cube(), "Cube requires at least one expression")
	expectErrContains(t, "empty grouping sets", pg.Default.Select(usersID).From(users).GroupingSets(), "GroupingSets requires at least one set")
}

func TestLateral(t *testing.T) {
	pgSub := pg.Default.Select(ordersTotal).From(orders).Where(ordersUserID.EqField(usersID))
	check(t, "lateral cross join pg", pg.Default.
		Select(usersID, squill.Raw("x.total")).From(users).
		CrossJoin(squill.Lateral(pgSub, "x")),
		`SELECT "users"."id", x.total FROM "users" CROSS JOIN LATERAL (SELECT "orders"."total" FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "x"`,
		nil)

	check(t, "lateral left join pg", pg.Default.
		Select(usersID).From(users).
		LeftJoin(squill.Lateral(pgSub, "x"), squill.Raw("true")),
		`SELECT "users"."id" FROM "users" LEFT JOIN LATERAL (SELECT "orders"."total" FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "x" ON true`,
		nil)

	mSub := mysql.Default.Select(ordersTotal).From(orders).Where(ordersUserID.EqField(usersID))
	check(t, "lateral mysql", mysql.Default.
		Select(usersID, squill.Raw("x.total")).From(users).
		CrossJoin(squill.Lateral(mSub, "x")),
		"SELECT `users`.`id`, x.total FROM `users` CROSS JOIN LATERAL (SELECT `orders`.`total` FROM `orders` WHERE `orders`.`user_id` = `users`.`id`) AS `x`",
		nil)

	checkErr(t, "lateral sqlite unsupported", sqlite.Default.
		Select(usersID).From(users).CrossJoin(squill.Lateral(squill.Raw("1"), "x")), squill.FeatureLateral)
	checkErr(t, "lateral oracle unsupported", oracle.Default.
		Select(usersID).From(users).CrossJoin(squill.Lateral(squill.Raw("1 FROM dual"), "x")), squill.FeatureLateral)
}

func TestUpdateJoinMySQL(t *testing.T) {
	check(t, "update join mysql", mysql.Default.
		Update(users).
		Join(orders, ordersUserID.EqField(usersID)).
		Set("users.name", "x").
		Where(ordersTotal.Gt(int64(10))),
		"UPDATE `users` JOIN `orders` ON `orders`.`user_id` = `users`.`id` SET `users`.`name` = ? WHERE `orders`.`total` > ?",
		[]any{"x", int64(10)})

	check(t, "qualified set pg", pg.Default.Update(users).Set("users.name", "x").Where(usersID.Eq(int64(1))),
		`UPDATE "users" SET "users"."name" = $1 WHERE "users"."id" = $2`, []any{"x", int64(1)})

	for _, d := range []squill.Dialect{squill.Postgres, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		q := squill.New(d).Update(users).Join(orders, ordersUserID.EqField(usersID)).Set("name", "x")
		checkErr(t, "update join "+d.Name(), q, squill.FeatureUpdateJoin)
	}
}

func TestParenthesizedSetOps(t *testing.T) {
	a := pg.Default.Select(usersID).From(users)
	b := pg.Default.Select(ordersUserID).From(orders)
	check(t, "parenthesized union pg", pg.Default.Union(a, b).Parenthesized(),
		`(SELECT "users"."id" FROM "users") UNION (SELECT "orders"."user_id" FROM "orders")`, nil)

	check(t, "parenthesized intersect mysql", mysql.Default.
		Intersect(mysql.Default.Select(squill.Raw("1")), mysql.Default.Select(squill.Raw("2"))).Parenthesized(),
		"(SELECT 1) INTERSECT (SELECT 2)", nil)

	check(t, "parenthesized except oracle", oracle.Default.
		Except(oracle.Default.Select(squill.Raw("1 FROM dual")), oracle.Default.Select(squill.Raw("2 FROM dual"))).Parenthesized(),
		`(SELECT 1 FROM dual) EXCEPT (SELECT 2 FROM dual)`, nil)

	checkErr(t, "parenthesized set ops sqlite", sqlite.Default.
		Union(sqlite.Default.Select(squill.Raw("1")), sqlite.Default.Select(squill.Raw("2"))).Parenthesized(),
		squill.FeatureParenthesizedSetOps)
}

func TestValuesStatement(t *testing.T) {
	rows := [][]any{{int64(1), "a"}, {int64(2), "b"}}

	check(t, "values pg", pg.Default.Values(rows...),
		`VALUES ($1, $2), ($3, $4)`, []any{int64(1), "a", int64(2), "b"})

	check(t, "values sqlite", sqlite.Default.Values(rows...),
		`VALUES (?, ?), (?, ?)`, []any{int64(1), "a", int64(2), "b"})

	check(t, "values mysql emulated", mysql.Default.Values(rows...),
		"VALUES ROW(?, ?), ROW(?, ?)", []any{int64(1), "a", int64(2), "b"})

	check(t, "values in subquery", pg.Default.
		Select(squill.Raw("column1")).
		From(squill.Subquery(pg.Default.Values([]any{int64(1)}, []any{int64(2)}), "v")),
		`SELECT column1 FROM (VALUES ($1), ($2)) AS "v"`, []any{int64(1), int64(2)})

	checkErr(t, "values oracle unsupported", oracle.Default.Values(rows...), squill.FeatureValuesStatement)
	expectErrContains(t, "values empty", pg.Default.Values(), "requires at least one row")
}

func TestQuantifiedComparisons(t *testing.T) {
	sub := pg.Default.Select(ordersTotal).From(orders).Where(ordersUserID.EqField(usersID))

	check(t, "any pg", pg.Default.Select(usersID).From(users).Where(squill.Any(ordersTotal, ">", sub)),
		`SELECT "users"."id" FROM "users" WHERE "orders"."total" > ANY (SELECT "orders"."total" FROM "orders" WHERE "orders"."user_id" = "users"."id")`, nil)

	check(t, "all pg", pg.Default.Select(usersID).From(users).Where(squill.All(ordersTotal, ">=", sub)),
		`SELECT "users"."id" FROM "users" WHERE "orders"."total" >= ALL (SELECT "orders"."total" FROM "orders" WHERE "orders"."user_id" = "users"."id")`, nil)

	check(t, "some mysql", mysql.Default.
		Select(usersID).From(users).Where(
		squill.Some(ordersTotal, "<", mysql.Default.Select(ordersTotal).From(orders)),
	),
		"SELECT `users`.`id` FROM `users` WHERE `orders`.`total` < SOME (SELECT `orders`.`total` FROM `orders`)", nil)

	checkErr(t, "quantified sqlite unsupported", sqlite.Default.
		Select(usersID).From(users).Where(squill.Any(ordersTotal, ">", sqlite.Default.Select(ordersTotal).From(orders))),
		squill.FeatureQuantified)

	expectErrContains(t, "quantified invalid op", pg.Default.Select(usersID).From(users).Where(squill.Any(ordersTotal, "LIKE", sub)),
		"invalid comparison operator")
	expectErrContains(t, "quantified nil subquery", pg.Default.Select(usersID).From(users).Where(squill.Any(ordersTotal, ">", nil)),
		"requires a subquery")
}

func TestRowValueComparisons(t *testing.T) {
	check(t, "row gt pg", pg.Default.
		Select(ordersID).From(orders).
		Where(squill.Row(ordersUserID, ordersTotal).Gt(squill.RowVals(int64(1), int64(100)))),
		`SELECT "orders"."id" FROM "orders" WHERE ("orders"."user_id", "orders"."total") > ($1, $2)`,
		[]any{int64(1), int64(100)})

	check(t, "row eq mysql", mysql.Default.
		Select(ordersID).From(orders).
		Where(squill.Row(ordersUserID, ordersTotal).Eq(squill.RowVals(int64(1), int64(100)))),
		"SELECT `orders`.`id` FROM `orders` WHERE (`orders`.`user_id`, `orders`.`total`) = (?, ?)",
		[]any{int64(1), int64(100)})

	// Oracle does not support row-value comparison operators (ORA-01796).
	checkErr(t, "row oracle unsupported", oracle.Default.
		Select(ordersID).From(orders).
		Where(squill.Row(ordersUserID, ordersTotal).Lte(squill.RowVals(int64(1), int64(100)))),
		squill.FeatureRowValues)

	check(t, "row gt sqlite", sqlite.Default.
		Select(ordersID).From(orders).
		Where(squill.Row(ordersUserID, ordersTotal).Gt(squill.RowVals(int64(1), int64(100)))),
		`SELECT "orders"."id" FROM "orders" WHERE ("orders"."user_id", "orders"."total") > (?, ?)`,
		[]any{int64(1), int64(100)})

	check(t, "row with raw column tuple", pg.Default.
		Select(ordersID).From(orders).
		Where(squill.Row(ordersUserID, ordersTotal).Ne(squill.Row(usersID, usersID))),
		`SELECT "orders"."id" FROM "orders" WHERE ("orders"."user_id", "orders"."total") <> ("users"."id", "users"."id")`, nil)

	expectErrContains(t, "empty row", pg.Default.Select(usersID).From(users).Where(squill.Row().Eq(squill.RowVals(int64(1)))),
		"Row requires at least one expression")
}

func TestStringAgg(t *testing.T) {
	check(t, "string_agg pg", pg.Default.
		Select(squill.StringAgg(usersName, ",")).From(users),
		`SELECT STRING_AGG("users"."name", $1) FROM "users"`, []any{","})

	check(t, "string_agg pg order", pg.Default.
		Select(squill.StringAgg(usersName, ",").OrderBy(squill.Asc(usersID))).From(users),
		`SELECT STRING_AGG("users"."name", $1 ORDER BY "users"."id" ASC) FROM "users"`, []any{","})

	check(t, "string_agg sqlite", sqlite.Default.
		Select(squill.StringAgg(usersName, ",")).From(users),
		`SELECT GROUP_CONCAT("users"."name", ?) FROM "users"`, []any{","})

	check(t, "string_agg sqlite order", sqlite.Default.
		Select(squill.StringAgg(usersName, ",").OrderBy(squill.Desc(usersID))).From(users),
		`SELECT GROUP_CONCAT("users"."name", ? ORDER BY "users"."id" DESC) FROM "users"`, []any{","})

	check(t, "string_agg mysql", mysql.Default.
		Select(squill.StringAgg(usersName, ",").OrderBy(squill.Asc(usersID))).From(users),
		"SELECT GROUP_CONCAT(`users`.`name` ORDER BY `users`.`id` ASC SEPARATOR ',') FROM `users`", nil)

	check(t, "string_agg oracle default order", oracle.Default.
		Select(squill.StringAgg(usersName, ",")).From(users),
		`SELECT LISTAGG("users"."name", ',') WITHIN GROUP (ORDER BY NULL) FROM "users"`, nil)

	check(t, "string_agg oracle order", oracle.V11.
		Select(squill.StringAgg(usersName, ",").OrderBy(squill.Asc(usersID))).From(users),
		`SELECT LISTAGG("users"."name", ',') WITHIN GROUP (ORDER BY "users"."id" ASC) FROM "users"`, nil)

	// Separator with a quote is escaped for the dialects that inline literals.
	check(t, "string_agg mysql quote sep", mysql.Default.
		Select(squill.StringAgg(usersName, "a'b")).From(users),
		"SELECT GROUP_CONCAT(`users`.`name` SEPARATOR 'a''b') FROM `users`", nil)

	check(t, "string_agg aliased", pg.Default.
		Select(squill.As(squill.StringAgg(usersName, ","), "names")).From(users),
		`SELECT STRING_AGG("users"."name", $1) AS "names" FROM "users"`, []any{","})
}

func TestAlterTable(t *testing.T) {
	check(t, "alter add column pg", pg.Default.AlterTable("users").AddColumn("age", squill.Int32),
		`ALTER TABLE "users" ADD COLUMN "age" INTEGER`, nil)

	check(t, "alter multiple pg", pg.Default.AlterTable("users").
		AddColumn("age", squill.Int32).
		DropColumn("old_col"),
		`ALTER TABLE "users" ADD COLUMN "age" INTEGER, DROP COLUMN "old_col"`, nil)

	// PostgreSQL cannot combine RENAME COLUMN with other actions in one ALTER TABLE.
	checkErr(t, "alter rename combined pg unsupported", pg.Default.AlterTable("users").
		AddColumn("age", squill.Int32).
		RenameColumn("a", "b"), squill.FeatureAlterRenameCombined)

	check(t, "alter multiple mysql", mysql.Default.AlterTable("users").
		AddColumn("age", squill.Int32).
		DropColumn("old_col").
		RenameColumn("a", "b"),
		"ALTER TABLE `users` ADD COLUMN `age` INT, DROP COLUMN `old_col`, RENAME COLUMN `a` TO `b`", nil)

	check(t, "alter oracle add column", oracle.Default.AlterTable("users").AddColumn("age", squill.Int32),
		`ALTER TABLE "users" ADD ("age" NUMBER(10))`, nil)

	check(t, "alter oracle rename", oracle.V11.AlterTable("users").RenameColumn("a", "b"),
		`ALTER TABLE "users" RENAME COLUMN "a" TO "b"`, nil)

	check(t, "alter sqlite add column", sqlite.Default.AlterTable("users").AddColumn("score", squill.Decimal(10, 2)),
		`ALTER TABLE "users" ADD COLUMN "score" NUMERIC(10,2)`, nil)

	checkErr(t, "alter multiple sqlite unsupported", sqlite.Default.AlterTable("users").
		AddColumn("a", squill.Int32).DropColumn("b"), squill.FeatureAlterMultipleActions)
	checkErr(t, "alter multiple oracle unsupported", oracle.Default.AlterTable("users").
		AddColumn("a", squill.Int32).DropColumn("b"), squill.FeatureAlterMultipleActions)

	expectErrContains(t, "alter no table", pg.Default.AlterTable("").AddColumn("a", squill.Int32), "requires a table name")
	expectErrContains(t, "alter no action", pg.Default.AlterTable("users"), "requires at least one action")
	expectErrContains(t, "alter add empty name", pg.Default.AlterTable("users").AddColumn("", squill.Int32), "AddColumn requires a column name")
	expectErrContains(t, "alter drop empty name", pg.Default.AlterTable("users").DropColumn(""), "DropColumn requires a column name")
	expectErrContains(t, "alter rename empty", pg.Default.AlterTable("users").RenameColumn("a", ""), "RenameColumn requires old and new column names")
	expectErrContains(t, "alter bad type", pg.Default.AlterTable("users").AddColumn("x", squill.Type{}), "unset column type")
}
