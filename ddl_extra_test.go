package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestAlterTableExtras(t *testing.T) {
	check(t, "alter column type pg", pg.Default.AlterTable("users").AlterColumn("name", squill.Text),
		`ALTER TABLE "users" ALTER COLUMN "name" TYPE TEXT`, nil)
	check(t, "alter column type mysql", mysql.Default.AlterTable("users").AlterColumn("name", squill.Text),
		"ALTER TABLE `users` MODIFY COLUMN `name` LONGTEXT", nil)
	check(t, "alter column type oracle12", oracle.Default.AlterTable("users").AlterColumn("name", squill.Text),
		`ALTER TABLE "users" MODIFY ("name" CLOB)`, nil)
	check(t, "alter column type oracle11", oracle.V11.AlterTable("users").AlterColumn("name", squill.Text),
		`ALTER TABLE "users" MODIFY ("name" CLOB)`, nil)
	checkErr(t, "alter column type sqlite", sqlite.Default.AlterTable("users").AlterColumn("name", squill.Text),
		squill.FeatureAlterColumnType)

	check(t, "column default pg", pg.Default.AlterTable("users").ColumnDefault("active", true),
		`ALTER TABLE "users" ALTER COLUMN "active" SET DEFAULT TRUE`, nil)
	check(t, "column default mysql", mysql.Default.AlterTable("users").ColumnDefault("name", "x"),
		"ALTER TABLE `users` ALTER COLUMN `name` SET DEFAULT 'x'", nil)
	check(t, "column default oracle", oracle.Default.AlterTable("users").ColumnDefault("active", true),
		`ALTER TABLE "users" MODIFY ("active" DEFAULT 1)`, nil)
	check(t, "column default expr pg", pg.Default.AlterTable("users").ColumnDefaultExpr("created_at", squill.Raw("CURRENT_TIMESTAMP")),
		`ALTER TABLE "users" ALTER COLUMN "created_at" SET DEFAULT CURRENT_TIMESTAMP`, nil)
	check(t, "drop column default pg", pg.Default.AlterTable("users").DropColumnDefault("name"),
		`ALTER TABLE "users" ALTER COLUMN "name" DROP DEFAULT`, nil)
	check(t, "drop column default oracle", oracle.Default.AlterTable("users").DropColumnDefault("name"),
		`ALTER TABLE "users" MODIFY ("name" DEFAULT NULL)`, nil)
	checkErr(t, "column default sqlite", sqlite.Default.AlterTable("users").ColumnDefault("name", "x"),
		squill.FeatureAlterColumnDefault)

	check(t, "set not null pg", pg.Default.AlterTable("users").SetNotNull("name"),
		`ALTER TABLE "users" ALTER COLUMN "name" SET NOT NULL`, nil)
	check(t, "drop not null pg", pg.Default.AlterTable("users").DropNotNull("name"),
		`ALTER TABLE "users" ALTER COLUMN "name" DROP NOT NULL`, nil)
	check(t, "set not null oracle", oracle.Default.AlterTable("users").SetNotNull("name"),
		`ALTER TABLE "users" MODIFY ("name" NOT NULL)`, nil)
	check(t, "drop not null oracle11", oracle.V11.AlterTable("users").DropNotNull("name"),
		`ALTER TABLE "users" MODIFY ("name" NULL)`, nil)
	checkErr(t, "set not null mysql", mysql.Default.AlterTable("users").SetNotNull("name"),
		squill.FeatureAlterColumnNotNull)

	check(t, "add unique pg", pg.Default.AlterTable("users").AddUnique("users_name_uq", "name"),
		`ALTER TABLE "users" ADD CONSTRAINT "users_name_uq" UNIQUE ("name")`, nil)
	check(t, "add check pg", pg.Default.AlterTable("users").AddCheck("users_name_ck", squill.Raw(`length("name") > 0`)),
		`ALTER TABLE "users" ADD CONSTRAINT "users_name_ck" CHECK (length("name") > 0)`, nil)
	check(t, "add foreign key pg", pg.Default.AlterTable("orders").
		AddForeignKey("orders_user_fk", []string{"user_id"}, users, "id"),
		`ALTER TABLE "orders" ADD CONSTRAINT "orders_user_fk" FOREIGN KEY ("user_id") REFERENCES "users" ("id")`, nil)
	checkErr(t, "add constraint sqlite", sqlite.Default.AlterTable("users").AddUnique("uq", "name"),
		squill.FeatureAlterAddConstraint)
	expectErrContains(t, "add check binds rejected", pg.Default.AlterTable("users").
		AddCheck("ck", squill.Raw("length(?)", "x")), "DDL expression cannot contain bound parameters")

	check(t, "drop constraint pg", pg.Default.AlterTable("users").DropConstraint("users_name_uq"),
		`ALTER TABLE "users" DROP CONSTRAINT "users_name_uq"`, nil)
	check(t, "drop constraint oracle11", oracle.V11.AlterTable("users").DropConstraint("users_name_uq"),
		`ALTER TABLE "users" DROP CONSTRAINT "users_name_uq"`, nil)
	check(t, "drop constraint mysql unique", mysql.Default.AlterTable("users").
		DropConstraint("users_name_uq", squill.ConstraintUnique),
		"ALTER TABLE `users` DROP INDEX `users_name_uq`", nil)
	check(t, "drop constraint mysql check", mysql.Default.AlterTable("users").
		DropConstraint("users_name_ck", squill.ConstraintCheck),
		"ALTER TABLE `users` DROP CHECK `users_name_ck`", nil)
	check(t, "drop constraint mysql foreign key", mysql.Default.AlterTable("orders").
		DropConstraint("orders_user_fk", squill.ConstraintForeignKey),
		"ALTER TABLE `orders` DROP FOREIGN KEY `orders_user_fk`", nil)
	check(t, "drop constraint mysql primary key", mysql.Default.AlterTable("users").
		DropConstraint("ignored", squill.ConstraintPrimaryKey),
		"ALTER TABLE `users` DROP PRIMARY KEY", nil)
	expectErrContains(t, "drop constraint mysql needs kind", mysql.Default.AlterTable("users").
		DropConstraint("users_name_uq"), "requires a ConstraintKind on MySQL")
	checkErr(t, "drop constraint sqlite", sqlite.Default.AlterTable("users").DropConstraint("users_name_uq"),
		squill.FeatureAlterDropConstraint)

	check(t, "rename table pg", pg.Default.AlterTable("users").RenameTable("people"),
		`ALTER TABLE "users" RENAME TO "people"`, nil)
	check(t, "rename table mysql", mysql.Default.AlterTable("users").RenameTable("people"),
		"ALTER TABLE `users` RENAME TO `people`", nil)
	check(t, "rename table sqlite", sqlite.Default.AlterTable("users").RenameTable("people"),
		`ALTER TABLE "users" RENAME TO "people"`, nil)
	check(t, "rename table oracle12", oracle.Default.AlterTable("users").RenameTable("people"),
		`ALTER TABLE "users" RENAME TO "people"`, nil)

	// Rename combined with other actions stays rejected on PostgreSQL.
	checkErr(t, "rename combined pg", pg.Default.AlterTable("users").
		RenameTable("people").AddUnique("uq", "name"), squill.FeatureAlterRenameCombined)
}

func TestIndexExtras(t *testing.T) {
	check(t, "index expression pg", pg.Default.CreateIndex("users_lower_name").On("users").
		Expressions(squill.Raw("lower(name)")),
		`CREATE INDEX "users_lower_name" ON "users" (lower(name))`, nil)
	check(t, "index expression mysql", mysql.Default.CreateIndex("users_lower_name").On("users").
		Expressions(squill.Raw("lower(name)")),
		"CREATE INDEX `users_lower_name` ON `users` ((lower(name)))", nil)
	check(t, "index expression sqlite", sqlite.Default.CreateIndex("users_lower_name").On("users").
		Expressions(squill.Raw("lower(name)")),
		`CREATE INDEX "users_lower_name" ON "users" (lower(name))`, nil)
	check(t, "index expression oracle", oracle.Default.CreateIndex("users_lower_name").On("users").
		Expressions(squill.Raw("lower(name)")),
		`CREATE INDEX "users_lower_name" ON "users" (lower(name))`, nil)

	check(t, "index desc pg", pg.Default.CreateIndex("users_id_desc").On("users").
		Columns("active", "id").Descend("id"),
		`CREATE INDEX "users_id_desc" ON "users" ("active", "id" DESC)`, nil)
	check(t, "index desc mysql", mysql.Default.CreateIndex("users_id_desc").On("users").
		Columns("id").Descend("id"),
		"CREATE INDEX `users_id_desc` ON `users` (`id` DESC)", nil)

	check(t, "index include pg", pg.Default.CreateIndex("users_id_inc").On("users").
		Columns("id").Include("name"),
		`CREATE INDEX "users_id_inc" ON "users" ("id") INCLUDE ("name")`, nil)
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "index include "+d.Name(), squill.New(d).CreateIndex("i").On("users").
			Columns("id").Include("name"), squill.FeatureIndexInclude)
	}

	expectErrContains(t, "descend unknown column", pg.Default.CreateIndex("i").On("users").
		Columns("id").Descend("nope"), `requires the column in Columns`)
	expectErrContains(t, "index expression binds rejected", pg.Default.CreateIndex("i").On("users").
		Expressions(squill.Raw("lower(?)", "x")), "DDL expression cannot contain bound parameters")
}

func TestCreateTableAsAndTemporary(t *testing.T) {
	check(t, "ctas pg", pg.Default.CreateTableAs("active_users", pg.Default.
		Select(usersID).From(users).Where(usersActive.Eq(true))),
		`CREATE TABLE "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = $1`,
		[]any{true})

	check(t, "ctas columns mysql", mysql.Default.CreateTableAs("active_users", mysql.Default.
		Select(usersID).From(users)).Columns("id"),
		"CREATE TABLE `active_users` (`id`) AS SELECT `users`.`id` FROM `users`", nil)

	check(t, "ctas temporary sqlite", sqlite.Default.CreateTableAs("active_users", sqlite.Default.
		Select(usersID).From(users)).Temporary(),
		`CREATE TEMPORARY TABLE "active_users" AS SELECT "users"."id" FROM "users"`, nil)

	check(t, "ctas temporary oracle", oracle.Default.CreateTableAs("active_users", oracle.Default.
		Select(usersID).From(users)).Temporary(),
		`CREATE GLOBAL TEMPORARY TABLE "active_users" AS SELECT "users"."id" FROM "users"`, nil)

	check(t, "temporary table pg", pg.Default.CreateTable("tmp").Temporary().Column("id", squill.Int32),
		`CREATE TEMPORARY TABLE "tmp" ("id" INTEGER)`, nil)
	check(t, "temporary table oracle11", oracle.V11.CreateTable("tmp").Temporary().Column("id", squill.Int32),
		`CREATE GLOBAL TEMPORARY TABLE "tmp" ("id" NUMBER(10))`, nil)

	check(t, "generated column pg", pg.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).GeneratedAs(squill.Raw("a + 1")),
		`CREATE TABLE "gen" ("a" INTEGER, "b" INTEGER GENERATED ALWAYS AS (a + 1) STORED)`, nil)
	check(t, "generated column mysql", mysql.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).GeneratedAs(squill.Raw("a + 1")),
		"CREATE TABLE `gen` (`a` INT, `b` INT GENERATED ALWAYS AS (a + 1) STORED)", nil)
	check(t, "generated column oracle", oracle.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).GeneratedAs(squill.Raw("a + 1")),
		`CREATE TABLE "gen" ("a" NUMBER(10), "b" NUMBER(10) GENERATED ALWAYS AS (a + 1) VIRTUAL)`, nil)
	check(t, "generated column sqlite", sqlite.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).GeneratedAs(squill.Raw("a + 1")),
		`CREATE TABLE "gen" ("a" INTEGER, "b" INTEGER GENERATED ALWAYS AS (a + 1) STORED)`, nil)

	expectErrContains(t, "generated plus default", pg.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).Default(1).GeneratedAs(squill.Raw("a + 1")),
		"cannot be combined with Default")
	expectErrContains(t, "generated binds rejected", pg.Default.CreateTable("gen").
		Column("a", squill.Int32).
		Column("b", squill.Int32).GeneratedAs(squill.Raw("a + ?", 1)),
		"DDL expression cannot contain bound parameters")
}

func TestViewsAndSequences(t *testing.T) {
	check(t, "create view pg", pg.Default.CreateView("v", pg.Default.Select(usersID).From(users)),
		`CREATE VIEW "v" AS SELECT "users"."id" FROM "users"`, nil)
	check(t, "create view columns pg", pg.Default.CreateView("v", pg.Default.Select(usersID).From(users)).Columns("uid"),
		`CREATE VIEW "v" ("uid") AS SELECT "users"."id" FROM "users"`, nil)
	check(t, "create or replace view pg", pg.Default.CreateView("v", pg.Default.Select(usersID).From(users)).OrReplace(),
		`CREATE OR REPLACE VIEW "v" AS SELECT "users"."id" FROM "users"`, nil)
	check(t, "create or replace view mysql", mysql.Default.CreateView("v", mysql.Default.Select(usersID).From(users)).OrReplace(),
		"CREATE OR REPLACE VIEW `v` AS SELECT `users`.`id` FROM `users`", nil)
	check(t, "create or replace view oracle", oracle.Default.CreateView("v", oracle.Default.Select(usersID).From(users)).OrReplace(),
		`CREATE OR REPLACE VIEW "v" AS SELECT "users"."id" FROM "users"`, nil)
	check(t, "create view if not exists sqlite", sqlite.Default.CreateView("v", sqlite.Default.Select(usersID).From(users)).IfNotExists(),
		`CREATE VIEW IF NOT EXISTS "v" AS SELECT "users"."id" FROM "users"`, nil)
	expectErrContains(t, "view replace plus if not exists", pg.Default.
		CreateView("v", pg.Default.Select(usersID).From(users)).OrReplace().IfNotExists(),
		"cannot be combined with IfNotExists")
	checkErr(t, "view or replace sqlite", sqlite.Default.
		CreateView("v", sqlite.Default.Select(usersID).From(users)).OrReplace(), squill.FeatureCreateViewOrReplace)
	checkErr(t, "view if not exists pg", pg.Default.
		CreateView("v", pg.Default.Select(usersID).From(users)).IfNotExists(), squill.FeatureCreateViewIfNotExists)

	check(t, "drop view pg", pg.Default.DropView("v"), `DROP VIEW "v"`, nil)
	check(t, "drop view if exists pg", pg.Default.DropView("v").IfExists(), `DROP VIEW IF EXISTS "v"`, nil)
	check(t, "drop view if exists sqlite", sqlite.Default.DropView("v").IfExists(), `DROP VIEW IF EXISTS "v"`, nil)
	checkErr(t, "drop view if exists oracle12", oracle.Default.DropView("v").IfExists(), squill.FeatureDropViewIfExists)
	checkErr(t, "drop view if exists oracle11", oracle.V11.DropView("v").IfExists(), squill.FeatureDropViewIfExists)

	check(t, "create sequence pg", pg.Default.CreateSequence("s").
		Start(10).IncrementBy(5).Cache(10).Cycle(),
		`CREATE SEQUENCE "s" START WITH 10 INCREMENT BY 5 CACHE 10 CYCLE`, nil)
	check(t, "create sequence oracle", oracle.Default.CreateSequence("s").
		Start(1).IncrementBy(1).MaxValue(1000).Cycle(),
		`CREATE SEQUENCE "s" START WITH 1 INCREMENT BY 1 MAXVALUE 1000 CYCLE`, nil)
	expectErrContains(t, "oracle cycle needs maxvalue", oracle.Default.CreateSequence("s").Cycle(),
		"requires MaxValue()")
	check(t, "drop sequence pg", pg.Default.DropSequence("s"), `DROP SEQUENCE "s"`, nil)
	check(t, "drop sequence if exists pg", pg.Default.DropSequence("s").IfExists(), `DROP SEQUENCE IF EXISTS "s"`, nil)
	check(t, "drop sequence oracle11", oracle.V11.DropSequence("s"), `DROP SEQUENCE "s"`, nil)
	checkErr(t, "create sequence mysql", mysql.Default.CreateSequence("s"), squill.FeatureCreateSequence)
	checkErr(t, "create sequence sqlite", sqlite.Default.CreateSequence("s"), squill.FeatureCreateSequence)
	checkErr(t, "drop sequence mysql", mysql.Default.DropSequence("s"), squill.FeatureDropSequence)
	checkErr(t, "drop sequence if exists oracle", oracle.Default.DropSequence("s").IfExists(),
		squill.FeatureDropSequenceIfExists)
}

func TestInsertModifiers(t *testing.T) {
	check(t, "insert ignore mysql", mysql.Default.InsertInto(users).Columns("email").Values("a@x").Ignore(),
		"INSERT IGNORE INTO `users` (`email`) VALUES (?)", []any{"a@x"})
	check(t, "insert ignore sqlite", sqlite.Default.InsertInto(users).Columns("email").Values("a@x").Ignore(),
		`INSERT OR IGNORE INTO "users" ("email") VALUES (?)`, []any{"a@x"})
	check(t, "replace into mysql", mysql.Default.ReplaceInto(users).Columns("email").Values("a@x"),
		"REPLACE INTO `users` (`email`) VALUES (?)", []any{"a@x"})
	check(t, "replace into sqlite", sqlite.Default.ReplaceInto(users).Columns("email").Values("a@x"),
		`INSERT OR REPLACE INTO "users" ("email") VALUES (?)`, []any{"a@x"})
	check(t, "replace from select mysql", mysql.Default.ReplaceInto(users).Columns("email").
		FromSelect(mysql.Default.Select(usersName).From(users)),
		"REPLACE INTO `users` (`email`) SELECT `users`.`name` FROM `users`", nil)

	checkErr(t, "insert ignore pg", pg.Default.InsertInto(users).Columns("email").Values("a@x").Ignore(),
		squill.FeatureInsertIgnore)
	checkErr(t, "insert ignore oracle12", oracle.Default.InsertInto(users).Columns("email").Values("a@x").Ignore(),
		squill.FeatureInsertIgnore)
	checkErr(t, "replace into pg", pg.Default.ReplaceInto(users).Columns("email").Values("a@x"),
		squill.FeatureReplaceInto)
	checkErr(t, "replace into oracle11", oracle.V11.ReplaceInto(users).Columns("email").Values("a@x"),
		squill.FeatureReplaceInto)

	expectErrContains(t, "ignore plus replace", mysql.Default.ReplaceInto(users).Ignore().
		Columns("email").Values("a@x"), "cannot be combined with ReplaceInto")
	expectErrContains(t, "ignore plus upsert", mysql.Default.InsertInto(users).Ignore().
		Columns("email").Values("a@x").OnConflict("email").DoUpdate("email"),
		"cannot be combined with OnConflict")
}
