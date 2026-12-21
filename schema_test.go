package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestSchemaQualifiedTableSelect(t *testing.T) {
	pub := squill.TIn("public", "users")
	id := squill.NewField[int64](pub, "id")

	check(t, "pg schema table", pg.Default.Select(id).From(pub),
		`SELECT "public"."users"."id" FROM "public"."users"`, nil)
	check(t, "mysql schema table", mysql.Default.Select(id).From(pub),
		"SELECT `public`.`users`.`id` FROM `public`.`users`", nil)
	check(t, "sqlite schema table", sqlite.Default.Select(id).From(pub),
		`SELECT "public"."users"."id" FROM "public"."users"`, nil)
	check(t, "oracle12 schema table", oracle.Default.Select(id).From(pub),
		`SELECT "public"."users"."id" FROM "public"."users"`, nil)
	check(t, "oracle11 schema table", oracle.V11.Select(id).From(pub),
		`SELECT "public"."users"."id" FROM "public"."users"`, nil)

	// InSchema preserves the table identity and copies it (As/InSchema chain).
	check(t, "in schema", pg.Default.Select(squill.T("users").InSchema("app").Col("id")).From(squill.T("users").InSchema("app")),
		`SELECT "app"."users"."id" FROM "app"."users"`, nil)

	// With an alias the alias qualifies columns; the table keeps its schema.
	aliased := squill.T("users").InSchema("app").As("u")
	check(t, "schema with alias pg", pg.Default.Select(squill.NewField[int64](aliased, "id")).From(aliased),
		`SELECT "u"."id" FROM "app"."users" AS "u"`, nil)
	check(t, "schema with alias oracle", oracle.Default.Select(squill.NewField[int64](aliased, "id")).From(aliased),
		`SELECT "u"."id" FROM "app"."users" "u"`, nil)

	// Joins qualify each side by schema.
	ordersPub := squill.TIn("shop", "orders")
	ordersUser := squill.NewField[int64](ordersPub, "user_id")
	check(t, "schema join", pg.Default.Select(id).From(pub).LeftJoin(ordersPub, ordersUser.EqField(id)),
		`SELECT "public"."users"."id" FROM "public"."users" LEFT JOIN "shop"."orders" ON "shop"."orders"."user_id" = "public"."users"."id"`, nil)

	// Quote characters inside schema/name/alias are still doubled.
	w := squill.TIn(`we"ird`, `t"bl`).As(`a"l`)
	check(t, "schema weird quotes", pg.Default.Select(squill.NewField[int64](w, `c"ol`)).From(w),
		`SELECT "a""l"."c""ol" FROM "we""ird"."t""bl" AS "a""l"`, nil)
}

func TestSchemaQualifiedDDL(t *testing.T) {
	check(t, "create table schema pg",
		pg.Default.CreateTable("public.users").Column("id", squill.BigInt).PrimaryKey(),
		`CREATE TABLE "public"."users" ("id" BIGINT PRIMARY KEY)`, nil)
	check(t, "create table schema mysql",
		mysql.Default.CreateTable("app.users").Column("id", squill.BigInt).PrimaryKey(),
		"CREATE TABLE `app`.`users` (`id` BIGINT PRIMARY KEY)", nil)
	check(t, "create table schema oracle",
		oracle.Default.CreateTable("app.users").Column("id", squill.BigInt).PrimaryKey(),
		`CREATE TABLE "app"."users" ("id" NUMBER(19) PRIMARY KEY)`, nil)

	check(t, "drop table schema pg", pg.Default.DropTable("public.users"),
		`DROP TABLE "public"."users"`, nil)
	check(t, "drop table schema if exists mysql", mysql.Default.DropTable("app.users").IfExists(),
		"DROP TABLE IF EXISTS `app`.`users`", nil)
	check(t, "truncate schema oracle", oracle.Default.Truncate("app.users"),
		`TRUNCATE TABLE "app"."users"`, nil)
	check(t, "alter table schema pg", pg.Default.AlterTable("public.users").AddColumn("age", squill.Int32),
		`ALTER TABLE "public"."users" ADD COLUMN "age" INTEGER`, nil)

	// Index names stay single identifiers; the table is schema-qualified.
	check(t, "create index on schema table pg",
		pg.Default.CreateIndex("users_email_idx").On("public.users").Columns("email").Unique(),
		`CREATE UNIQUE INDEX "users_email_idx" ON "public"."users" ("email")`, nil)
}

func TestQualifiedColumnPaths(t *testing.T) {
	check(t, "update set qualified column pg",
		pg.Default.Update(users).Set("users.name", "bob").Where(usersID.Eq(int64(1))),
		`UPDATE "users" SET "users"."name" = $1 WHERE "users"."id" = $2`, []any{"bob", int64(1)})
	check(t, "update set qualified column weird quotes mysql",
		mysql.Default.Update(users).Set("u.c`ol", 1),
		"UPDATE `users` SET `u`.`c``ol` = ?", []any{1})
	// More than one dot is treated as a single identifier, never split.
	check(t, "create table multi-dot single ident pg",
		pg.Default.CreateTable("a.b.c").Column("id", squill.BigInt),
		`CREATE TABLE "a.b.c" ("id" BIGINT)`, nil)
}

func TestQuotedCTEName(t *testing.T) {
	cte := pg.Default.With(`c"te`, pg.Default.Select(usersID).From(users))
	check(t, "cte name quote", pg.Default.Select(squill.Raw("id")).From(cte.Ref()).With(cte),
		`WITH "c""te" AS (SELECT "users"."id" FROM "users") SELECT id FROM "c""te"`, nil)
}
