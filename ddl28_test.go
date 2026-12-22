package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestNamedConstraints(t *testing.T) {
	check(t, "named constraints pg", pg.Default.CreateTable("users").
		Column("id", squill.Int32).
		Column("email", squill.Text).
		Table().NamedPrimaryKey("users_pk", "id").
		NamedUnique("users_email_uq", "email").
		NamedCheck("users_email_ck", squill.Raw(`length("email") > 0`)),
		`CREATE TABLE "users" ("id" INTEGER, "email" TEXT, CONSTRAINT "users_pk" PRIMARY KEY ("id"), CONSTRAINT "users_email_uq" UNIQUE ("email"), CONSTRAINT "users_email_ck" CHECK (length("email") > 0))`, nil)

	check(t, "named constraints mysql", mysql.Default.CreateTable("users").
		Column("id", squill.Int32).
		Column("email", squill.Text).
		Table().NamedPrimaryKey("users_pk", "id").
		NamedUnique("users_email_uq", "email").
		NamedCheck("users_email_ck", squill.Raw("char_length(`email`) > 0")),
		"CREATE TABLE `users` (`id` INT, `email` LONGTEXT, CONSTRAINT `users_pk` PRIMARY KEY (`id`), CONSTRAINT `users_email_uq` UNIQUE (`email`), CONSTRAINT `users_email_ck` CHECK (char_length(`email`) > 0))", nil)

	check(t, "named constraints oracle", oracle.Default.CreateTable("users").
		Column("id", squill.Int32).
		Table().NamedPrimaryKey("users_pk", "id"),
		`CREATE TABLE "users" ("id" NUMBER(10), CONSTRAINT "users_pk" PRIMARY KEY ("id"))`, nil)

	check(t, "named constraints sqlite", sqlite.Default.CreateTable("users").
		Column("id", squill.Int32).
		Table().NamedPrimaryKey("users_pk", "id"),
		`CREATE TABLE "users" ("id" INTEGER, CONSTRAINT "users_pk" PRIMARY KEY ("id"))`, nil)

	check(t, "named foreign key pg", pg.Default.CreateTable("orders").
		Column("id", squill.Int32).
		Column("user_id", squill.Int32).
		Table().NamedForeignKey("orders_user_fk", []string{"user_id"}, users, "id").OnDelete("CASCADE"),
		`CREATE TABLE "orders" ("id" INTEGER, "user_id" INTEGER, CONSTRAINT "orders_user_fk" FOREIGN KEY ("user_id") REFERENCES "users" ("id") ON DELETE CASCADE)`, nil)

	// Named checks reject bound parameters like every DDL expression.
	expectErrContains(t, "named check binds rejected", pg.Default.CreateTable("users").
		Column("id", squill.Int32).
		Table().NamedCheck("ck", squill.Raw("length(?)", "x")), "DDL expression cannot contain bound parameters")
}

func TestAlterAddColumnOptions(t *testing.T) {
	check(t, "add column defaults pg", pg.Default.AlterTable("users").
		AddColumn("age", squill.Int32, squill.WithDefault(0), squill.WithNotNull()),
		`ALTER TABLE "users" ADD COLUMN "age" INTEGER DEFAULT 0 NOT NULL`, nil)
	check(t, "add column if not exists pg", pg.Default.AlterTable("users").
		AddColumn("age", squill.Int32, squill.WithIfNotExists()),
		`ALTER TABLE "users" ADD COLUMN IF NOT EXISTS "age" INTEGER`, nil)
	check(t, "add column defaults mysql", mysql.Default.AlterTable("users").
		AddColumn("age", squill.Int32, squill.WithDefault(0), squill.WithNotNull()),
		"ALTER TABLE `users` ADD COLUMN `age` INT DEFAULT 0 NOT NULL", nil)
	check(t, "add column defaults oracle", oracle.Default.AlterTable("users").
		AddColumn("age", squill.Int32, squill.WithDefault(0), squill.WithNotNull()),
		`ALTER TABLE "users" ADD ("age" NUMBER(10) DEFAULT 0 NOT NULL)`, nil)

	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "add column if not exists "+d.Name(), squill.New(d).AlterTable("users").
			AddColumn("age", squill.Int32, squill.WithIfNotExists()), squill.FeatureAlterAddColumnIfNotExists)
	}

	check(t, "drop column if exists pg", pg.Default.AlterTable("users").DropColumnIfExists("age"),
		`ALTER TABLE "users" DROP COLUMN IF EXISTS "age"`, nil)
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "drop column if exists "+d.Name(), squill.New(d).AlterTable("users").
			DropColumnIfExists("age"), squill.FeatureDropColumnIfExists)
	}
}

func TestDropTableCascade(t *testing.T) {
	check(t, "drop table cascade pg", pg.Default.DropTable("old").Cascade(), `DROP TABLE "old" CASCADE`, nil)
	check(t, "drop table restrict pg", pg.Default.DropTable("old").IfExists().Restrict(), `DROP TABLE IF EXISTS "old" RESTRICT`, nil)
	check(t, "drop table cascade oracle12", oracle.Default.DropTable("old").Cascade(), `DROP TABLE "old" CASCADE CONSTRAINTS`, nil)
	check(t, "drop table cascade oracle11", oracle.V11.DropTable("old").Cascade(), `DROP TABLE "old" CASCADE CONSTRAINTS`, nil)

	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite} {
		checkErr(t, "drop table cascade "+d.Name(), squill.New(d).DropTable("old").Cascade(), squill.FeatureDropTableCascade)
	}
	checkErr(t, "drop table restrict oracle", oracle.Default.DropTable("old").Restrict(), squill.FeatureDropTableCascade)
}

func TestSequenceValues(t *testing.T) {
	check(t, "sequence values pg", pg.Default.Select(squill.NextVal("users_seq"), squill.CurrVal("users_seq")),
		`SELECT nextval('users_seq'), currval('users_seq')`, nil)
	check(t, "sequence values oracle12", oracle.Default.Select(squill.NextVal("users_seq")),
		`SELECT "users_seq".NEXTVAL`, nil)
	check(t, "sequence values oracle11", oracle.V11.Select(squill.CurrVal("users_seq")),
		`SELECT "users_seq".CURRVAL`, nil)
	check(t, "sequence value escaping pg", pg.Default.Select(squill.NextVal("a'b")),
		`SELECT nextval('a''b')`, nil)
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite} {
		checkErr(t, "sequence values "+d.Name(), squill.New(d).Select(squill.NextVal("s")), squill.FeatureSequenceValues)
	}
	expectErrContains(t, "sequence value empty name", pg.Default.Select(squill.NextVal("")), "requires a sequence name")
}

func TestIndexUsingAndConcurrently(t *testing.T) {
	check(t, "index using pg", pg.Default.CreateIndex("users_id_idx").On("users").
		Columns("id").Using("btree"),
		`CREATE INDEX "users_id_idx" ON "users" USING btree ("id")`, nil)
	check(t, "index using mysql", mysql.Default.CreateIndex("users_id_idx").On("users").
		Columns("id").Descend("id").Using("BTREE"),
		"CREATE INDEX `users_id_idx` ON `users` (`id` DESC) USING BTREE", nil)
	check(t, "index concurrently pg", pg.Default.CreateIndex("users_id_idx").On("users").
		Columns("id").Concurrently(),
		`CREATE INDEX CONCURRENTLY "users_id_idx" ON "users" ("id")`, nil)
	check(t, "index using concurrently unique pg", pg.Default.CreateIndex("users_id_idx").On("users").
		Columns("id").Unique().Using("hash").Concurrently(),
		`CREATE UNIQUE INDEX CONCURRENTLY "users_id_idx" ON "users" USING hash ("id")`, nil)

	for _, d := range []squill.Dialect{squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "index using "+d.Name(), squill.New(d).CreateIndex("i").On("users").
			Columns("id").Using("btree"), squill.FeatureIndexUsing)
	}
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "index concurrently "+d.Name(), squill.New(d).CreateIndex("i").On("users").
			Columns("id").Concurrently(), squill.FeatureIndexConcurrently)
	}
	expectErrContains(t, "index invalid method", pg.Default.CreateIndex("i").On("users").
		Columns("id").Using("b tree"), "invalid index method")
	expectErrContains(t, "index dotted method", pg.Default.CreateIndex("i").On("users").
		Columns("id").Using("btree.extra"), "invalid index method")
}

func TestViewCheckOption(t *testing.T) {
	check(t, "view check option pg", pg.Default.
		CreateView("v", pg.Default.Select(usersID).From(users)).WithCheckOption(),
		`CREATE VIEW "v" AS SELECT "users"."id" FROM "users" WITH CHECK OPTION`, nil)
	check(t, "view check option mysql", mysql.Default.
		CreateView("v", mysql.Default.Select(usersID).From(users)).WithCheckOption(),
		"CREATE VIEW `v` AS SELECT `users`.`id` FROM `users` WITH CHECK OPTION", nil)
	check(t, "view check option oracle", oracle.Default.
		CreateView("v", oracle.Default.Select(usersID).From(users)).OrReplace().WithCheckOption(),
		`CREATE OR REPLACE VIEW "v" AS SELECT "users"."id" FROM "users" WITH CHECK OPTION`, nil)
	checkErr(t, "view check option sqlite", sqlite.Default.
		CreateView("v", sqlite.Default.Select(usersID).From(users)).WithCheckOption(), squill.FeatureViewCheckOption)
}

func TestSchemas(t *testing.T) {
	check(t, "create schema pg", pg.Default.CreateSchema("app"), `CREATE SCHEMA "app"`, nil)
	check(t, "create schema if not exists pg", pg.Default.CreateSchema("app").IfNotExists(),
		`CREATE SCHEMA IF NOT EXISTS "app"`, nil)
	check(t, "create schema mysql", mysql.Default.CreateSchema("app").IfNotExists(),
		"CREATE SCHEMA IF NOT EXISTS `app`", nil)
	check(t, "drop schema pg", pg.Default.DropSchema("app"), `DROP SCHEMA "app"`, nil)
	check(t, "drop schema if exists cascade pg", pg.Default.DropSchema("app").IfExists().Cascade(),
		`DROP SCHEMA IF EXISTS "app" CASCADE`, nil)
	check(t, "drop schema mysql", mysql.Default.DropSchema("app").IfExists(),
		"DROP SCHEMA IF EXISTS `app`", nil)

	checkErr(t, "create schema sqlite", sqlite.Default.CreateSchema("app"), squill.FeatureCreateSchema)
	checkErr(t, "create schema oracle", oracle.Default.CreateSchema("app"), squill.FeatureCreateSchema)
	checkErr(t, "create schema if not exists oracle", oracle.Default.CreateSchema("app").IfNotExists(),
		squill.FeatureCreateSchemaIfNotExists)
	checkErr(t, "drop schema sqlite", sqlite.Default.DropSchema("app"), squill.FeatureDropSchema)
	checkErr(t, "drop schema if exists oracle", oracle.Default.DropSchema("app").IfExists(),
		squill.FeatureDropSchemaIfExists)
	checkErr(t, "drop schema cascade mysql", mysql.Default.DropSchema("app").Cascade(),
		squill.FeatureDropSchemaCascade)
	expectErrContains(t, "create schema empty", pg.Default.CreateSchema(""), "requires a schema name")
}

// recursiveNumbers builds WITH RECURSIVE nums(n) AS (1 UNION ALL n + 1 < 3).
func recursiveNumbers(db *squill.DB) *squill.CTE {
	q := db.UnionAll(
		db.Select(squill.Raw("1 AS n")),
		db.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
	)
	return db.WithRecursive("nums", q)
}

func TestCTESearchAndCycle(t *testing.T) {
	cte := recursiveNumbers(pg.Default).SearchDepthFirst([]string{"n"}, "ord")
	check(t, "cte search depth pg", pg.Default.
		Select(squill.Raw("n"), squill.Raw("ord")).From(cte.Ref()).With(cte),
		`WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" SELECT n, ord FROM "nums"`, nil)

	cte = recursiveNumbers(pg.Default).SearchBreadthFirst([]string{"n"}, "ord")
	check(t, "cte search breadth pg", pg.Default.
		Select(squill.Raw("n")).From(cte.Ref()).With(cte),
		`WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH BREADTH FIRST BY "n" SET "ord" SELECT n FROM "nums"`, nil)

	cte = recursiveNumbers(pg.Default).
		Cycle([]string{"n"}, "is_cycle", true, false).
		CycleUsing("path")
	check(t, "cte cycle using pg", pg.Default.
		Select(squill.Raw("n")).From(cte.Ref()).With(cte),
		`WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) CYCLE "n" SET "is_cycle" TO TRUE DEFAULT FALSE USING "path" SELECT n FROM "nums"`, nil)

	cte = recursiveNumbers(oracle.Default).Cycle([]string{"n"}, "is_cycle", 1, 0)
	check(t, "cte cycle oracle12", oracle.Default.
		Select(squill.Raw("n")).From(cte.Ref()).With(cte),
		`WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) CYCLE "n" SET "is_cycle" TO 1 DEFAULT 0 SELECT n FROM "nums"`, nil)

	cte = recursiveNumbers(oracle.V11).SearchDepthFirst([]string{"n"}, "ord")
	check(t, "cte search oracle11", oracle.V11.
		Select(squill.Raw("n")).From(cte.Ref()).With(cte),
		`WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" SELECT n FROM "nums"`, nil)

	checkErr(t, "cte search mysql", mysql.Default.
		Select(squill.Raw("n")).From(recursiveNumbers(mysql.Default).SearchDepthFirst([]string{"n"}, "ord").Ref()).
		With(recursiveNumbers(mysql.Default).SearchDepthFirst([]string{"n"}, "ord")), squill.FeatureCTESearch)
	checkErr(t, "cte search sqlite", sqlite.Default.
		Select(squill.Raw("n")).From(recursiveNumbers(sqlite.Default).SearchDepthFirst([]string{"n"}, "ord").Ref()).
		With(recursiveNumbers(sqlite.Default).SearchDepthFirst([]string{"n"}, "ord")), squill.FeatureCTESearch)
	expectErrContains(t, "cte cycle pg needs using", pg.Default.
		Select(squill.Raw("n")).From(recursiveNumbers(pg.Default).Cycle([]string{"n"}, "is_cycle", true, false).Ref()).
		With(recursiveNumbers(pg.Default).Cycle([]string{"n"}, "is_cycle", true, false)), "CTE CYCLE")
	checkErr(t, "cte cycle using oracle", oracle.Default.
		Select(squill.Raw("n")).From(recursiveNumbers(oracle.Default).
		Cycle([]string{"n"}, "is_cycle", 1, 0).CycleUsing("path").Ref()).
		With(recursiveNumbers(oracle.Default).Cycle([]string{"n"}, "is_cycle", 1, 0).CycleUsing("path")),
		squill.FeatureCTECycleUsing)

	// Clone copies the SEARCH/CYCLE slices.
	original := recursiveNumbers(pg.Default).SearchDepthFirst([]string{"n"}, "ord").
		Cycle([]string{"n"}, "is_cycle", true, false).CycleUsing("path")
	cloned := original.Clone()
	check(t, "cte clone search cycle original", pg.Default.Select(squill.Raw("n")).From(original.Ref()).With(original),
		`WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" CYCLE "n" SET "is_cycle" TO TRUE DEFAULT FALSE USING "path" SELECT n FROM "nums"`, nil)
	check(t, "cte clone search cycle copy", pg.Default.Select(squill.Raw("n")).From(cloned.Ref()).With(cloned),
		`WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" CYCLE "n" SET "is_cycle" TO TRUE DEFAULT FALSE USING "path" SELECT n FROM "nums"`, nil)
}

func TestSelectInto(t *testing.T) {
	check(t, "select into pg", pg.Default.Select(usersID).From(users).Where(usersActive.Eq(true)).Into("users_copy"),
		`SELECT "users"."id" INTO "users_copy" FROM "users" WHERE "users"."active" = $1`, []any{true})
	check(t, "select into schema pg", pg.Default.Select(usersID).From(users).Into("app.users_copy"),
		`SELECT "users"."id" INTO "app"."users_copy" FROM "users"`, nil)

	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "select into "+d.Name(), squill.New(d).Select(usersID).From(users).Into("t2"),
			squill.FeatureSelectInto)
	}
}
