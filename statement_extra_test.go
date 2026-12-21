package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestNullSafeDistinct(t *testing.T) {
	check(t, "is distinct from pg", pg.Default.Select(usersID).From(users).Where(usersName.IsDistinctFrom("x")),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" IS DISTINCT FROM $1`, []any{"x"})

	check(t, "is not distinct from pg", pg.Default.Select(usersID).From(users).Where(usersName.IsNotDistinctFrom("x")),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" IS NOT DISTINCT FROM $1`, []any{"x"})

	check(t, "is distinct from sqlite", sqlite.Default.Select(usersID).From(users).Where(usersName.IsDistinctFrom("x")),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" IS DISTINCT FROM ?`, []any{"x"})

	// MySQL uses the null-safe equality operator (<=>), so operands are
	// rendered once. Oracle has no <=> and is emulated with NULL checks.
	check(t, "is distinct from mysql emulated", mysql.Default.Select(usersID).From(users).Where(usersName.IsDistinctFrom("x")),
		"SELECT `users`.`id` FROM `users` WHERE NOT (`users`.`name` <=> ?)",
		[]any{"x"})

	check(t, "is not distinct from mysql", mysql.Default.Select(usersID).From(users).Where(usersName.IsNotDistinctFrom("x")),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`name` <=> ?", []any{"x"})

	check(t, "is not distinct from oracle emulated", oracle.Default.Select(usersID).From(users).Where(usersName.IsNotDistinctFrom("x")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" = :1 OR ("users"."name" IS NULL AND :2 IS NULL))`,
		[]any{"x", "x"})

	// Field-to-field has no bound values.
	check(t, "is distinct from columns mysql", mysql.Default.Select(usersID).From(users).Where(usersName.IsDistinctFromField(usersName)),
		"SELECT `users`.`id` FROM `users` WHERE NOT (`users`.`name` <=> `users`.`name`)",
		nil)
}

func TestIsTrueIsFalse(t *testing.T) {
	check(t, "is true pg", pg.Default.Select(usersID).From(users).Where(squill.IsTrue(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS TRUE`, nil)
	check(t, "is false pg", pg.Default.Select(usersID).From(users).Where(squill.IsFalse(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS FALSE`, nil)
	check(t, "is true mysql", mysql.Default.Select(usersID).From(users).Where(squill.IsTrue(usersActive)),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`active` IS TRUE", nil)
	check(t, "is true oracle emulated", oracle.Default.Select(usersID).From(users).Where(squill.IsTrue(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = 1`, nil)
	check(t, "is false oracle emulated", oracle.V11.Select(usersID).From(users).Where(squill.IsFalse(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = 0`, nil)
}

func TestDropTableTruncate(t *testing.T) {
	check(t, "drop if exists pg", pg.Default.DropTable("users").IfExists(),
		`DROP TABLE IF EXISTS "users"`, nil)
	check(t, "drop if exists mysql", mysql.Default.DropTable("users").IfExists(),
		"DROP TABLE IF EXISTS `users`", nil)
	check(t, "drop if exists sqlite", sqlite.Default.DropTable("users").IfExists(),
		`DROP TABLE IF EXISTS "users"`, nil)
	check(t, "drop oracle", oracle.Default.DropTable("users"),
		`DROP TABLE "users"`, nil)
	checkErr(t, "drop if exists oracle12", oracle.Default.DropTable("users").IfExists(), squill.FeatureDropIfExists)
	checkErr(t, "drop if exists oracle11", oracle.V11.DropTable("users").IfExists(), squill.FeatureDropIfExists)

	check(t, "truncate pg", pg.Default.Truncate("users"), `TRUNCATE TABLE "users"`, nil)
	check(t, "truncate mysql", mysql.Default.Truncate("users"), "TRUNCATE TABLE `users`", nil)
	check(t, "truncate oracle", oracle.V11.Truncate("users"), `TRUNCATE TABLE "users"`, nil)
	checkErr(t, "truncate sqlite unsupported", sqlite.Default.Truncate("users"), squill.FeatureTruncate)

	expectErrContains(t, "drop empty table", pg.Default.DropTable(""), "requires a table name")
	expectErrContains(t, "truncate empty table", pg.Default.Truncate(""), "requires a table name")
}

func TestCreateIndex(t *testing.T) {
	check(t, "create index pg", pg.Default.CreateIndex("idx_users_email").On("users").Columns("email", "name"),
		`CREATE INDEX "idx_users_email" ON "users" ("email", "name")`, nil)
	check(t, "create unique index mysql", mysql.Default.CreateIndex("idx_users_email").On("users").Columns("email").Unique(),
		"CREATE UNIQUE INDEX `idx_users_email` ON `users` (`email`)", nil)
	check(t, "create index oracle", oracle.Default.CreateIndex("idx_users_email").On("users").Columns("email"),
		`CREATE INDEX "idx_users_email" ON "users" ("email")`, nil)
	check(t, "create index sqlite", sqlite.Default.CreateIndex("idx").On("users").Columns("id"),
		`CREATE INDEX "idx" ON "users" ("id")`, nil)

	expectErrContains(t, "index no name", pg.Default.CreateIndex("").On("users").Columns("id"), "requires an index name")
	expectErrContains(t, "index no table", pg.Default.CreateIndex("idx").Columns("id"), "requires On(table)")
	expectErrContains(t, "index no columns", pg.Default.CreateIndex("idx").On("users"), "requires at least one column")
}

func TestInsertFromSelectAndDefaultValues(t *testing.T) {
	archive := squill.T("archive")

	check(t, "insert from select pg", pg.Default.
		InsertInto(archive).Columns("id").
		FromSelect(pg.Default.Select(ordersID).From(orders).Where(ordersTotal.Gt(int64(50))).Limit(10)),
		`INSERT INTO "archive" ("id") SELECT "orders"."id" FROM "orders" WHERE "orders"."total" > $1 LIMIT 10`,
		[]any{int64(50)})

	check(t, "insert from select mysql", mysql.Default.
		InsertInto(archive).Columns("id").
		FromSelect(mysql.Default.Select(ordersID).From(orders).Where(ordersTotal.Gt(int64(50)))),
		"INSERT INTO `archive` (`id`) SELECT `orders`.`id` FROM `orders` WHERE `orders`.`total` > ?",
		[]any{int64(50)})

	check(t, "insert from select oracle", oracle.V11.
		InsertInto(archive).Columns("id").
		FromSelect(oracle.V11.Select(ordersID).From(orders).Where(ordersTotal.Gt(int64(50)))),
		`INSERT INTO "archive" ("id") SELECT "orders"."id" FROM "orders" WHERE "orders"."total" > :1`,
		[]any{int64(50)})

	check(t, "default values pg", pg.Default.InsertInto(users).DefaultValues(),
		`INSERT INTO "users" DEFAULT VALUES`, nil)
	check(t, "default values pg returning", pg.Default.InsertInto(users).DefaultValues().Returning(usersID),
		`INSERT INTO "users" DEFAULT VALUES RETURNING "id"`, nil)
	check(t, "default values sqlite", sqlite.Default.InsertInto(users).DefaultValues(),
		`INSERT INTO "users" DEFAULT VALUES`, nil)
	check(t, "default values mysql emulated", mysql.Default.InsertInto(users).DefaultValues(),
		"INSERT INTO `users` () VALUES ()", nil)

	checkErr(t, "default values oracle12 unsupported", oracle.Default.InsertInto(users).DefaultValues(), squill.FeatureDefaultValues)
	checkErr(t, "default values oracle11 unsupported", oracle.V11.InsertInto(users).DefaultValues(), squill.FeatureDefaultValues)

	expectErrContains(t, "values+fromselect", pg.Default.InsertInto(users).Columns("id").Values(int64(1)).
		FromSelect(pg.Default.Select(usersID).From(users)), "cannot combine Values() and FromSelect()")
	expectErrContains(t, "defaultvalues+columns", pg.Default.InsertInto(users).Columns("id").DefaultValues(),
		"DefaultValues cannot be combined")
	expectErrContains(t, "fromselect+upsert", pg.Default.InsertInto(users).Columns("id").
		FromSelect(pg.Default.Select(usersID).From(users)).OnConflict("id").DoUpdate("id"),
		"upsert with FromSelect() is not supported")
}

func TestUpdateFromAndDeleteUsing(t *testing.T) {
	check(t, "update from pg", pg.Default.
		Update(users).Set("name", "x").
		From(orders).
		Where(ordersUserID.EqField(usersID), ordersTotal.Gt(int64(10))).
		Returning(usersID),
		`UPDATE "users" SET "name" = $1 FROM "orders" WHERE "orders"."user_id" = "users"."id" AND "orders"."total" > $2 RETURNING "id"`,
		[]any{"x", int64(10)})

	check(t, "update from sqlite", sqlite.Default.
		Update(users).Set("name", "x").
		From(orders).
		Where(ordersUserID.EqField(usersID)),
		`UPDATE "users" SET "name" = ? FROM "orders" WHERE "orders"."user_id" = "users"."id"`,
		[]any{"x"})

	checkErr(t, "update from mysql unsupported", mysql.Default.Update(users).Set("name", "x").From(orders), squill.FeatureUpdateFrom)
	checkErr(t, "update from oracle unsupported", oracle.Default.Update(users).Set("name", "x").From(orders), squill.FeatureUpdateFrom)

	check(t, "delete using pg", pg.Default.
		DeleteFrom(users).
		Using(orders).
		Where(ordersUserID.EqField(usersID), ordersTotal.Lt(int64(10))),
		`DELETE FROM "users" USING "orders" WHERE "orders"."user_id" = "users"."id" AND "orders"."total" < $1`,
		[]any{int64(10)})

	checkErr(t, "delete using mysql unsupported", mysql.Default.DeleteFrom(users).Using(orders), squill.FeatureDeleteUsing)
	checkErr(t, "delete using oracle unsupported", oracle.Default.DeleteFrom(users).Using(orders), squill.FeatureDeleteUsing)
	checkErr(t, "delete using sqlite unsupported", sqlite.Default.DeleteFrom(users).Using(orders), squill.FeatureDeleteUsing)
}

func TestCTEMaterialized(t *testing.T) {
	build := func(d squill.Dialect, materialized bool) query {
		f := squill.New(d)
		cte := f.With("x", f.Select(squill.Raw("1 AS n")))
		if materialized {
			cte.Materialized()
		} else {
			cte.NotMaterialized()
		}
		return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
	}

	check(t, "cte materialized pg", build(squill.Postgres, true),
		`WITH "x" AS MATERIALIZED (SELECT 1 AS n) SELECT n FROM "x"`, nil)
	check(t, "cte not materialized sqlite", build(squill.SQLite, false),
		`WITH "x" AS NOT MATERIALIZED (SELECT 1 AS n) SELECT n FROM "x"`, nil)

	checkErr(t, "cte materialized mysql unsupported", build(squill.MySQL, true), squill.FeatureCTEMaterialized)
	checkErr(t, "cte materialized oracle unsupported", build(squill.Oracle12, true), squill.FeatureCTEMaterialized)
}

func TestDistinctOn(t *testing.T) {
	check(t, "distinct on pg", pg.Default.
		Select(usersActive, usersID).DistinctOn(usersActive).From(users).
		OrderBy(squill.Asc(usersID)),
		`SELECT DISTINCT ON ("users"."active") "users"."active", "users"."id" FROM "users" ORDER BY "users"."id" ASC`, nil)

	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "distinct on "+d.Name(), squill.New(d).Select(usersID).DistinctOn(usersActive).From(users), squill.FeatureDistinctOn)
	}

	expectErrContains(t, "distinct + distinct on", pg.Default.Select(usersID).Distinct().DistinctOn(usersActive).From(users),
		"cannot combine Distinct() and DistinctOn()")
}

func TestRowLocking(t *testing.T) {
	check(t, "for update skip locked pg", pg.Default.
		Select(usersID).From(users).Where(usersActive.Eq(true)).
		OrderBy(squill.Asc(usersID)).Limit(10).
		ForUpdate().SkipLocked(),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 ORDER BY "users"."id" ASC LIMIT 10 FOR UPDATE SKIP LOCKED`,
		[]any{true})

	check(t, "for update nowait mysql", mysql.Default.
		Select(usersID).From(users).Where(usersActive.Eq(true)).
		ForUpdate().NoWait(),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? FOR UPDATE NOWAIT",
		[]any{true})

	check(t, "for share pg", pg.Default.Select(usersID).From(users).ForShare(),
		`SELECT "users"."id" FROM "users" FOR SHARE`, nil)

	check(t, "for share mysql", mysql.Default.Select(usersID).From(users).ForShare(),
		"SELECT `users`.`id` FROM `users` FOR SHARE", nil)

	check(t, "for update oracle12", oracle.Default.Select(usersID).From(users).ForUpdate().SkipLocked(),
		`SELECT "users"."id" FROM "users" FOR UPDATE SKIP LOCKED`, nil)

	// Oracle 11g ROWNUM pagination wraps first; FOR UPDATE follows the wrapper.
	check(t, "for update oracle11 paginated", oracle.V11.Select(usersID).From(users).Limit(5).ForUpdate(),
		`SELECT * FROM (SELECT "users"."id" FROM "users") sqlb_w WHERE ROWNUM <= 5 FOR UPDATE`, nil)

	checkErr(t, "for update sqlite unsupported", sqlite.Default.Select(usersID).From(users).ForUpdate(), squill.FeatureForUpdate)
	checkErr(t, "for share oracle12 unsupported", oracle.Default.Select(usersID).From(users).ForShare(), squill.FeatureForShare)
	checkErr(t, "for share sqlite unsupported", sqlite.Default.Select(usersID).From(users).ForShare(), squill.FeatureForShare)

	expectErrContains(t, "skip locked without lock", pg.Default.Select(usersID).From(users).SkipLocked(),
		"require ForUpdate() or ForShare()")
	expectErrContains(t, "nowait without lock", pg.Default.Select(usersID).From(users).NoWait(),
		"require ForUpdate() or ForShare()")
}

func TestIntersectExcept(t *testing.T) {
	pgDB := pg.Default
	a := pgDB.Select(usersID).From(users)
	b := pgDB.Select(ordersUserID).From(orders)
	c := pgDB.Select(squill.Raw("1"))

	check(t, "intersect", pgDB.Intersect(a, b),
		`SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders"`, nil)

	check(t, "except chain", pgDB.Intersect(a, b).Except(c).OrderBy(squill.Raw("1")).Limit(5),
		`SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" EXCEPT SELECT 1 ORDER BY 1 LIMIT 5`, nil)

	check(t, "except mysql", mysql.Default.Except(
		mysql.Default.Select(usersID).From(users),
		mysql.Default.Select(usersID).From(users).Where(usersActive.Eq(true)),
	),
		"SELECT `users`.`id` FROM `users` EXCEPT SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ?",
		[]any{true})

	// Existing UNION/UNION ALL still work after generalizing the ops.
	check(t, "union still works", pgDB.Union(a, b),
		`SELECT "users"."id" FROM "users" UNION SELECT "orders"."user_id" FROM "orders"`, nil)
}
