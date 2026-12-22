package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestTupleIn(t *testing.T) {
	pair := func(vals ...any) squill.RowValue { return squill.RowVals(vals...) }

	check(t, "tuple in pg",
		pg.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).In(pair(int64(1), "a"), pair(int64(2), "b"))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id", "users"."name") IN (($1, $2), ($3, $4))`,
		[]any{int64(1), "a", int64(2), "b"})

	check(t, "tuple not in mysql",
		mysql.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).NotIn(pair(int64(1), "a"))),
		"SELECT `users`.`id` FROM `users` WHERE (`users`.`id`, `users`.`name`) NOT IN ((?, ?))",
		[]any{int64(1), "a"})

	check(t, "tuple in sqlite",
		sqlite.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).In(pair(int64(1), "a"), pair(int64(2), "b"))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id", "users"."name") IN ((?, ?), (?, ?))`,
		[]any{int64(1), "a", int64(2), "b"})

	// Oracle rejects row-value constructors (FeatureRowValues).
	checkErr(t, "tuple in oracle unsupported",
		oracle.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).In(pair(int64(1), "a"))),
		squill.FeatureRowValues)

	// Empty tuple list mirrors scalar In()/NotIn().
	check(t, "tuple in empty", pg.Default.Select(usersID).From(users).Where(squill.Row(usersID, usersName).In()),
		`SELECT "users"."id" FROM "users" WHERE 1 = 0`, nil)
	check(t, "tuple not in empty", pg.Default.Select(usersID).From(users).Where(squill.Row(usersID, usersName).NotIn()),
		`SELECT "users"."id" FROM "users" WHERE 1 = 1`, nil)

	check(t, "tuple in subquery pg",
		pg.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).InQuery(pg.Default.Select(ordersUserID, ordersTotal).From(orders).Where(ordersTotal.Gt(int64(10))))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id", "users"."name") IN (SELECT "orders"."user_id", "orders"."total" FROM "orders" WHERE "orders"."total" > $1)`,
		[]any{int64(10)})

	check(t, "tuple not in subquery mysql",
		mysql.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).NotInQuery(mysql.Default.Select(ordersUserID, ordersTotal).From(orders))),
		"SELECT `users`.`id` FROM `users` WHERE (`users`.`id`, `users`.`name`) NOT IN (SELECT `orders`.`user_id`, `orders`.`total` FROM `orders`)",
		nil)
}

func TestLikeEscape(t *testing.T) {
	pat := `%a\%b_c%`

	check(t, "like escape pg", pg.Default.Select(usersID).From(users).Where(usersName.LikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" LIKE $1 ESCAPE E'\\'`, []any{pat})
	check(t, "like escape mysql", mysql.Default.Select(usersID).From(users).Where(usersName.LikeEscape(pat)),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`name` LIKE ? ESCAPE '\\\\'", []any{pat})
	check(t, "like escape sqlite", sqlite.Default.Select(usersID).From(users).Where(usersName.LikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" LIKE ? ESCAPE '\'`, []any{pat})
	check(t, "like escape oracle12", oracle.Default.Select(usersID).From(users).Where(usersName.LikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" LIKE :1 ESCAPE '\'`, []any{pat})
	check(t, "like escape oracle11", oracle.V11.Select(usersID).From(users).Where(usersName.LikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" LIKE :1 ESCAPE '\'`, []any{pat})

	check(t, "not like escape pg", pg.Default.Select(usersID).From(users).Where(usersName.NotLikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" NOT LIKE $1 ESCAPE E'\\'`, []any{pat})

	// Native ILIKE on PG carries the same ESCAPE clause.
	check(t, "ilike escape pg", pg.Default.Select(usersID).From(users).Where(usersName.ILikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" ILIKE $1 ESCAPE E'\\'`, []any{pat})

	// Emulated ILIKE appends ESCAPE after LOWER(...) with dialect-safe literal.
	check(t, "ilike escape mysql", mysql.Default.Select(usersID).From(users).Where(usersName.ILikeEscape(pat)),
		"SELECT `users`.`id` FROM `users` WHERE LOWER(`users`.`name`) LIKE LOWER(?) ESCAPE '\\\\'", []any{pat})
	check(t, "ilike escape sqlite", sqlite.Default.Select(usersID).From(users).Where(usersName.ILikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE LOWER("users"."name") LIKE LOWER(?) ESCAPE '\'`, []any{pat})
	check(t, "not ilike escape oracle", oracle.Default.Select(usersID).From(users).Where(usersName.NotILikeEscape(pat)),
		`SELECT "users"."id" FROM "users" WHERE LOWER("users"."name") NOT LIKE LOWER(:1) ESCAPE '\'`, []any{pat})
}

func TestEscapeLike(t *testing.T) {
	cases := []struct{ in, want string }{
		{"plain", "plain"},
		{"", ""},
		{"50%", `50\%`},
		{"a_b", `a\_b`},
		{`a\b`, `a\\b`},
		{`%_\%`, `\%\_\\\%`},
		{"héllo 世界", "héllo 世界"},
	}
	for _, tc := range cases {
		if got := squill.EscapeLike(tc.in); got != tc.want {
			t.Errorf("EscapeLike(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestIsUnknown(t *testing.T) {
	check(t, "is unknown pg", pg.Default.Select(usersID).From(users).Where(squill.IsUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS UNKNOWN`, nil)
	check(t, "is not unknown pg", pg.Default.Select(usersID).From(users).Where(squill.IsNotUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS NOT UNKNOWN`, nil)
	check(t, "is unknown mysql", mysql.Default.Select(usersID).From(users).Where(squill.IsUnknown(usersActive)),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`active` IS UNKNOWN", nil)
	check(t, "is not unknown mysql", mysql.Default.Select(usersID).From(users).Where(squill.IsNotUnknown(usersActive)),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`active` IS NOT UNKNOWN", nil)
	check(t, "is unknown sqlite emulated", sqlite.Default.Select(usersID).From(users).Where(squill.IsUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS NULL`, nil)
	check(t, "is not unknown sqlite emulated", sqlite.Default.Select(usersID).From(users).Where(squill.IsNotUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS NOT NULL`, nil)
	check(t, "is unknown oracle12 emulated", oracle.Default.Select(usersID).From(users).Where(squill.IsUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS NULL`, nil)
	check(t, "is not unknown oracle11 emulated", oracle.V11.Select(usersID).From(users).Where(squill.IsNotUnknown(usersActive)),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" IS NOT NULL`, nil)
}

func TestConditionalUpsert(t *testing.T) {
	cond := func(f *squill.DB) *squill.InsertBuilder {
		return f.InsertInto(users).Columns("email", "name").Values("a@x", "A").
			OnConflict("email").DoUpdate("name").
			Where(squill.Existing[bool]("active").Eq(true))
	}

	check(t, "upsert where pg", cond(squill.New(squill.Postgres)),
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "users"."active" = $3`,
		[]any{"a@x", "A", true})
	check(t, "upsert where sqlite", cond(squill.New(squill.SQLite)),
		`INSERT INTO "users" ("email", "name") VALUES (?, ?) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "users"."active" = ?`,
		[]any{"a@x", "A", true})
	check(t, "upsert where oracle12", cond(squill.New(squill.Oracle12)),
		`MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "name" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "name" = sqlb_s."name" WHERE sqlb_t."active" = :3 WHEN NOT MATCHED THEN INSERT ("email", "name") VALUES (sqlb_s."email", sqlb_s."name")`,
		[]any{"a@x", "A", true})
	check(t, "upsert where oracle11", cond(squill.New(squill.Oracle11)),
		`MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "name" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "name" = sqlb_s."name" WHERE sqlb_t."active" = :3 WHEN NOT MATCHED THEN INSERT ("email", "name") VALUES (sqlb_s."email", sqlb_s."name")`,
		[]any{"a@x", "A", true})

	// Schema-qualified and raw-string targets still qualify Existing correctly.
	check(t, "upsert where schema pg",
		pg.Default.InsertInto(squill.TIn("public", "users")).Columns("email", "name").Values("a@x", "A").
			OnConflict("email").DoUpdate("name").Where(squill.Existing[bool]("active").Eq(true)),
		`INSERT INTO "public"."users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "public"."users"."active" = $3`,
		[]any{"a@x", "A", true})
	check(t, "upsert where raw target pg",
		pg.Default.InsertInto("users").Columns("email", "name").Values("a@x", "A").
			OnConflict("email").DoUpdate("name").Where(squill.Existing[bool]("active").Eq(true)),
		`INSERT INTO users ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE users."active" = $3`,
		[]any{"a@x", "A", true})

	// MySQL has no WHERE clause on ON DUPLICATE KEY UPDATE.
	checkErr(t, "upsert where mysql unsupported", cond(mysql.Default), squill.FeatureUpsertUpdateWhere)

	expectErrContains(t, "upsert where without upsert",
		pg.Default.InsertInto(users).Columns("email").Values("a@x").Where(usersActive.Eq(true)),
		"Where on INSERT requires")
	expectErrContains(t, "upsert where with do nothing",
		pg.Default.InsertInto(users).Columns("email").Values("a@x").
			OnConflict("email").DoNothing().Where(usersActive.Eq(true)),
		"Where cannot be combined with DoNothing")
}

func TestUpsertOnConstraint(t *testing.T) {
	check(t, "upsert on constraint pg",
		pg.Default.InsertInto(users).Columns("email", "name").Values("a@x", "A").
			OnConflict().OnConstraint("users_email_key").DoUpdate("name"),
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ON CONSTRAINT "users_email_key" DO UPDATE SET "name" = EXCLUDED."name"`,
		[]any{"a@x", "A"})
	check(t, "upsert on constraint do nothing pg",
		pg.Default.InsertInto(users).Columns("email").Values("a@x").
			OnConflict().OnConstraint("users_email_key").DoNothing(),
		`INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT ON CONSTRAINT "users_email_key" DO NOTHING`,
		[]any{"a@x"})

	checkErr(t, "upsert on constraint sqlite", sqlite.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict().OnConstraint("c").DoNothing(), squill.FeatureUpsertOnConstraint)
	checkErr(t, "upsert on constraint mysql", mysql.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict().OnConstraint("c").DoUpdate("email"), squill.FeatureUpsertOnConstraint)
	checkErr(t, "upsert on constraint oracle", oracle.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict().OnConstraint("c").DoUpdate("email"), squill.FeatureUpsertOnConstraint)

	expectErrContains(t, "upsert on constraint with columns",
		pg.Default.InsertInto(users).Columns("email").Values("a@x").
			OnConflict("email").OnConstraint("c").DoUpdate("email"),
		"cannot be combined")
	expectErrContains(t, "upsert on constraint empty",
		pg.Default.InsertInto(users).Columns("email").Values("a@x").
			OnConflict().OnConstraint("").DoUpdate("email"),
		"OnConstraint requires a constraint name")
}

func TestSetOpAllAndExcept(t *testing.T) {
	pa := pg.Default.Select(usersID).From(users)
	pb := pg.Default.Select(ordersUserID).From(orders)

	check(t, "intersect all pg", pg.Default.IntersectAll(pa, pb),
		`SELECT "users"."id" FROM "users" INTERSECT ALL SELECT "orders"."user_id" FROM "orders"`, nil)
	check(t, "except all pg", pg.Default.ExceptAll(pa, pb),
		`SELECT "users"."id" FROM "users" EXCEPT ALL SELECT "orders"."user_id" FROM "orders"`, nil)
	check(t, "chained except all pg", pg.Default.Intersect(pa, pb).ExceptAll(pg.Default.Select(squill.Raw("1"))),
		`SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" EXCEPT ALL SELECT 1`, nil)

	ma := mysql.Default.Select(usersID).From(users)
	mb := mysql.Default.Select(ordersUserID).From(orders)
	check(t, "except all mysql", mysql.Default.ExceptAll(ma, mb),
		"SELECT `users`.`id` FROM `users` EXCEPT ALL SELECT `orders`.`user_id` FROM `orders`", nil)
	check(t, "intersect all mysql", mysql.Default.IntersectAll(ma, mb),
		"SELECT `users`.`id` FROM `users` INTERSECT ALL SELECT `orders`.`user_id` FROM `orders`", nil)

	// Oracle uses MINUS for EXCEPT; * ALL set operators are unsupported.
	check(t, "except oracle minus", oracle.Default.Except(
		oracle.Default.Select(usersID).From(users), oracle.Default.Select(ordersUserID).From(orders)),
		`SELECT "users"."id" FROM "users" MINUS SELECT "orders"."user_id" FROM "orders"`, nil)
	checkErr(t, "except all oracle unsupported", oracle.Default.ExceptAll(
		oracle.Default.Select(usersID).From(users), oracle.Default.Select(ordersUserID).From(orders)),
		squill.FeatureSetOpAll)
	checkErr(t, "intersect all sqlite unsupported", sqlite.Default.IntersectAll(
		sqlite.Default.Select(usersID).From(users), sqlite.Default.Select(ordersUserID).From(orders)),
		squill.FeatureSetOpAll)
	checkErr(t, "except all sqlite unsupported", sqlite.Default.ExceptAll(
		sqlite.Default.Select(usersID).From(users), sqlite.Default.Select(ordersUserID).From(orders)),
		squill.FeatureSetOpAll)
}

func TestJoinUsingAndNatural(t *testing.T) {
	check(t, "inner join using pg",
		pg.Default.Select(usersID).From(users).InnerJoinUsing(orders, "user_id"),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders" USING ("user_id")`, nil)
	check(t, "left join using mysql",
		mysql.Default.Select(usersID).From(users).LeftJoinUsing(orders, "user_id", "id"),
		"SELECT `users`.`id` FROM `users` LEFT JOIN `orders` USING (`user_id`, `id`)", nil)
	check(t, "right join using pg",
		pg.Default.Select(usersID).From(users).RightJoinUsing(orders, "user_id"),
		`SELECT "users"."id" FROM "users" RIGHT JOIN "orders" USING ("user_id")`, nil)
	check(t, "full join using oracle",
		oracle.Default.Select(usersID).From(users).FullJoinUsing(orders, "user_id"),
		`SELECT "users"."id" FROM "users" FULL OUTER JOIN "orders" USING ("user_id")`, nil)
	check(t, "join using quoted column sqlite",
		sqlite.Default.Select(usersID).From(users).InnerJoinUsing(orders, `c"ol`),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders" USING ("c""ol")`, nil)

	check(t, "natural join pg",
		pg.Default.Select(usersID).From(users).NaturalJoin(orders),
		`SELECT "users"."id" FROM "users" NATURAL INNER JOIN "orders"`, nil)
	check(t, "natural left join mysql",
		mysql.Default.Select(usersID).From(users).NaturalLeftJoin(orders),
		"SELECT `users`.`id` FROM `users` NATURAL LEFT JOIN `orders`", nil)
	check(t, "natural right join sqlite",
		sqlite.Default.Select(usersID).From(users).NaturalRightJoin(orders),
		`SELECT "users"."id" FROM "users" NATURAL RIGHT JOIN "orders"`, nil)
	check(t, "natural full join oracle",
		oracle.Default.Select(usersID).From(users).NaturalFullJoin(orders),
		`SELECT "users"."id" FROM "users" NATURAL FULL OUTER JOIN "orders"`, nil)

	checkErr(t, "natural full join mysql", mysql.Default.Select(usersID).From(users).NaturalFullJoin(orders),
		squill.FeatureFullJoin)
	checkErr(t, "full join using mysql", mysql.Default.Select(usersID).From(users).FullJoinUsing(orders, "user_id"),
		squill.FeatureFullJoin)

	expectErrContains(t, "join using empty",
		pg.Default.Select(usersID).From(users).InnerJoinUsing(orders),
		"USING requires at least one column")
}

func TestTableLevelConstraints(t *testing.T) {
	build := func(d squill.Dialect) query {
		return squill.New(d).CreateTable("orders").
			Column("id", squill.BigInt).NotNull().
			Column("user_id", squill.BigInt).NotNull().
			Column("total", squill.Int32).Default(0).
			Table().
			PrimaryKey("id", "user_id").
			Unique("user_id").
			ForeignKey([]string{"user_id"}, squill.TIn("app", "users"), "id").
			OnDelete("cascade").
			Check(squill.Raw("total >= 0"))
	}

	check(t, "table constraints pg", build(squill.Postgres),
		`CREATE TABLE "orders" ("id" BIGINT NOT NULL, "user_id" BIGINT NOT NULL, "total" INTEGER DEFAULT 0, PRIMARY KEY ("id", "user_id"), UNIQUE ("user_id"), FOREIGN KEY ("user_id") REFERENCES "app"."users" ("id") ON DELETE CASCADE, CHECK (total >= 0))`,
		nil)
	check(t, "table constraints mysql", build(squill.MySQL),
		"CREATE TABLE `orders` (`id` BIGINT NOT NULL, `user_id` BIGINT NOT NULL, `total` INT DEFAULT 0, PRIMARY KEY (`id`, `user_id`), UNIQUE (`user_id`), FOREIGN KEY (`user_id`) REFERENCES `app`.`users` (`id`) ON DELETE CASCADE, CHECK (total >= 0))",
		nil)
	check(t, "table constraints sqlite", build(squill.SQLite),
		`CREATE TABLE "orders" ("id" INTEGER NOT NULL, "user_id" INTEGER NOT NULL, "total" INTEGER DEFAULT 0, PRIMARY KEY ("id", "user_id"), UNIQUE ("user_id"), FOREIGN KEY ("user_id") REFERENCES "app"."users" ("id") ON DELETE CASCADE, CHECK (total >= 0))`,
		nil)
	check(t, "table constraints oracle12", build(squill.Oracle12),
		`CREATE TABLE "orders" ("id" NUMBER(19) NOT NULL, "user_id" NUMBER(19) NOT NULL, "total" NUMBER(10) DEFAULT 0, PRIMARY KEY ("id", "user_id"), UNIQUE ("user_id"), FOREIGN KEY ("user_id") REFERENCES "app"."users" ("id") ON DELETE CASCADE, CHECK (total >= 0))`,
		nil)
	check(t, "table constraints oracle11", build(squill.Oracle11),
		`CREATE TABLE "orders" ("id" NUMBER(19) NOT NULL, "user_id" NUMBER(19) NOT NULL, "total" NUMBER(10) DEFAULT 0, PRIMARY KEY ("id", "user_id"), UNIQUE ("user_id"), FOREIGN KEY ("user_id") REFERENCES "app"."users" ("id") ON DELETE CASCADE, CHECK (total >= 0))`,
		nil)

	// ON UPDATE is native on PG/MySQL/SQLite.\n	check(t, "fk on update pg",\n		pg.Default.CreateTable("orders").Column("user_id", squill.BigInt).\n			Table().ForeignKey([]string{"user_id"}, users, "id").OnDelete("CASCADE").OnUpdate("SET NULL"),\n		CREATE TABLE "orders" ("user_id" BIGINT, FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE ON UPDATE SET NULL), nil)\n\n	// Foreign key without explicit referenced columns (target primary key).
	check(t, "fk without ref cols pg",
		pg.Default.CreateTable("orders").Column("user_id", squill.BigInt).
			Table().ForeignKey([]string{"user_id"}, users),
		`CREATE TABLE "orders" ("user_id" BIGINT, FOREIGN KEY ("user_id") REFERENCES "users")`, nil)

	expectErrContains(t, "pk no cols", pg.Default.CreateTable("t").Column("id", squill.BigInt).Table().PrimaryKey(),
		"table PRIMARY KEY constraint requires at least one column")
	expectErrContains(t, "unique empty col", pg.Default.CreateTable("t").Column("id", squill.BigInt).Table().Unique(""),
		"table UNIQUE constraint has an empty column name")
	expectErrContains(t, "fk no cols", pg.Default.CreateTable("t").Column("id", squill.BigInt).
		Table().ForeignKey(nil, users), "table FOREIGN KEY constraint requires at least one column")
	expectErrContains(t, "fk bad action", pg.Default.CreateTable("t").Column("id", squill.BigInt).
		Table().ForeignKey([]string{"id"}, users).OnDelete("DROP"), "invalid referential action")
}

func TestCreateAndDropIndexExtras(t *testing.T) {
	check(t, "partial index pg",
		pg.Default.CreateIndex("users_active_email").On("public.users").Columns("email").
			Where(squill.Raw("active = TRUE")),
		`CREATE INDEX "users_active_email" ON "public"."users" ("email") WHERE active = TRUE`, nil)
	check(t, "index if not exists sqlite",
		sqlite.Default.CreateIndex("idx").On("users").Columns("email").IfNotExists().Unique(),
		`CREATE UNIQUE INDEX IF NOT EXISTS "idx" ON "users" ("email")`, nil)
	check(t, "partial index sqlite",
		sqlite.Default.CreateIndex("idx").On("users").Columns("email").Where(squill.Raw("active = 1")),
		`CREATE INDEX "idx" ON "users" ("email") WHERE active = 1`, nil)

	checkErr(t, "create index if not exists mysql",
		mysql.Default.CreateIndex("idx").On("users").Columns("email").IfNotExists(),
		squill.FeatureCreateIndexIfNotExists)
	checkErr(t, "create index if not exists oracle",
		oracle.Default.CreateIndex("idx").On("users").Columns("email").IfNotExists(),
		squill.FeatureCreateIndexIfNotExists)
	checkErr(t, "partial index mysql",
		mysql.Default.CreateIndex("idx").On("users").Columns("email").Where(squill.Raw("active = 1")),
		squill.FeaturePartialIndex)
	checkErr(t, "partial index oracle",
		oracle.Default.CreateIndex("idx").On("users").Columns("email").Where(squill.Raw("active = 1")),
		squill.FeaturePartialIndex)

	check(t, "drop index pg", pg.Default.DropIndex("idx"), `DROP INDEX "idx"`, nil)
	check(t, "drop index if exists pg", pg.Default.DropIndex("public.idx").IfExists(),
		`DROP INDEX IF EXISTS "public"."idx"`, nil)
	check(t, "drop index sqlite", sqlite.Default.DropIndex("idx"), `DROP INDEX "idx"`, nil)
	check(t, "drop index oracle", oracle.Default.DropIndex("idx"), `DROP INDEX "idx"`, nil)
	check(t, "drop index mysql on table", mysql.Default.DropIndex("idx").On("app.users"),
		"DROP INDEX `idx` ON `app`.`users`", nil)

	expectErrContains(t, "drop index mysql requires table", mysql.Default.DropIndex("idx"),
		"DROP INDEX requires On(table)")
	checkErr(t, "drop index if exists mysql", mysql.Default.DropIndex("idx").On("users").IfExists(),
		squill.FeatureDropIndexIfExists)
	checkErr(t, "drop index if exists oracle", oracle.Default.DropIndex("idx").IfExists(),
		squill.FeatureDropIndexIfExists)
	expectErrContains(t, "drop index empty", pg.Default.DropIndex(""), "DROP INDEX requires an index name")
}

func TestConditionalUpsertMultipleConds(t *testing.T) {
	q := pg.Default.InsertInto(users).Columns("email", "name").Values("a@x", "A").
		OnConflict("email").DoUpdate("name").
		Where(
			squill.Existing[bool]("active").Eq(true),
			squill.Existing[string]("name").Ne("locked"),
		)
	check(t, "upsert where multiple conds pg", q,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "users"."active" = $3 AND "users"."name" <> $4`,
		[]any{"a@x", "A", true, "locked"})

	qo := oracle.Default.InsertInto(users).Columns("email", "name").Values("a@x", "A").
		OnConflict("email").DoUpdate("name").
		Where(
			squill.Existing[bool]("active").Eq(true),
			squill.Existing[string]("name").Ne("locked"),
		)
	check(t, "upsert where multiple conds oracle", qo,
		`MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "name" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "name" = sqlb_s."name" WHERE sqlb_t."active" = :3 AND sqlb_t."name" <> :4 WHEN NOT MATCHED THEN INSERT ("email", "name") VALUES (sqlb_s."email", sqlb_s."name")`,
		[]any{"a@x", "A", true, "locked"})
}

func TestTupleInValidation(t *testing.T) {
	expectErrContains(t, "tuple in row width mismatch",
		pg.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).In(squill.RowVals(int64(1)))),
		"same number of expressions")
	expectErrContains(t, "tuple inquery nil",
		pg.Default.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).InQuery(nil)),
		"non-nil subquery")
}

func TestDDLRejectsBoundParameters(t *testing.T) {
	expectErrContains(t, "check constraint bound param",
		pg.Default.CreateTable("t").Column("active", squill.Bool).Table().Check(usersActive.Eq(true)),
		"DDL expression cannot contain bound parameters")
	expectErrContains(t, "partial index bound param",
		pg.Default.CreateIndex("idx").On("users").Columns("email").Where(usersActive.Eq(true)),
		"DDL expression cannot contain bound parameters")
	expectErrContains(t, "default expr bound param",
		pg.Default.CreateTable("t").Column("n", squill.BigInt).DefaultExpr(squill.Raw("x + ?", 1)),
		"DDL expression cannot contain bound parameters")

	// Constant Raw predicates still work (covered elsewhere); check a Raw with
	// multiple ANDed conditions on a partial index.
	check(t, "partial index multiple conds",
		pg.Default.CreateIndex("idx").On("users").Columns("email").
			Where(squill.Raw("active = TRUE"), squill.Raw("name IS NOT NULL")),
		`CREATE INDEX "idx" ON "users" ("email") WHERE active = TRUE AND name IS NOT NULL`, nil)
}

func TestForeignKeyDialectRules(t *testing.T) {
	// MySQL rejects REFERENCES table without a column list.
	checkErr(t, "mysql fk implicit target",
		mysql.Default.CreateTable("orders").Column("user_id", squill.BigInt).
			Table().ForeignKey([]string{"user_id"}, users),
		squill.FeatureForeignKeyImplicitTarget)
	check(t, "mysql fk on update/no action",
		mysql.Default.CreateTable("orders").Column("user_id", squill.BigInt).
			Table().ForeignKey([]string{"user_id"}, users, "id").OnDelete("NO ACTION").OnUpdate("CASCADE"),
		"CREATE TABLE `orders` (`user_id` BIGINT, FOREIGN KEY (`user_id`) REFERENCES `users` (`id`) ON DELETE NO ACTION ON UPDATE CASCADE)", nil)

	// Oracle has no ON UPDATE and only ON DELETE CASCADE / SET NULL.
	checkErr(t, "oracle fk on update",
		oracle.Default.CreateTable("orders").Column("user_id", squill.BigInt).
			Table().ForeignKey([]string{"user_id"}, users, "id").OnUpdate("CASCADE"),
		squill.FeatureForeignKeyOnUpdate)
	for _, action := range []string{"RESTRICT", "SET DEFAULT", "NO ACTION"} {
		checkErr(t, "oracle fk on delete "+action,
			oracle.Default.CreateTable("orders").Column("user_id", squill.BigInt).
				Table().ForeignKey([]string{"user_id"}, users, "id").OnDelete(action),
			squill.FeatureForeignKeyDeleteExtended)
	}
	check(t, "oracle fk cascade/set null",
		oracle.Default.CreateTable("orders").Column("user_id", squill.BigInt).
			Table().ForeignKey([]string{"user_id"}, users, "id").OnDelete("SET NULL"),
		`CREATE TABLE "orders" ("user_id" NUMBER(19), FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE SET NULL)`, nil)
}
