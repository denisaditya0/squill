package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

func Example_queriesDDLNamedConstraints() {
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateTable("users").
			Column("id", squill.BigInt).
			Column("email", squill.VarChar(255)).
			Table().
			NamedPrimaryKey("users_pk", "id").
			NamedUnique("users_email_uq", "email").
			NamedCheck("users_email_ck", squill.Raw(`length("email") > 0`))
	})
	// Output:
	// postgresql: CREATE TABLE "users" ("id" BIGINT, "email" VARCHAR(255), CONSTRAINT "users_pk" PRIMARY KEY ("id"), CONSTRAINT "users_email_uq" UNIQUE ("email"), CONSTRAINT "users_email_ck" CHECK (length("email") > 0))
	// mysql: CREATE TABLE `users` (`id` BIGINT, `email` VARCHAR(255), CONSTRAINT `users_pk` PRIMARY KEY (`id`), CONSTRAINT `users_email_uq` UNIQUE (`email`), CONSTRAINT `users_email_ck` CHECK (length("email") > 0))
	// sqlite: CREATE TABLE "users" ("id" INTEGER, "email" TEXT, CONSTRAINT "users_pk" PRIMARY KEY ("id"), CONSTRAINT "users_email_uq" UNIQUE ("email"), CONSTRAINT "users_email_ck" CHECK (length("email") > 0))
	// oracle (12c+): CREATE TABLE "users" ("id" NUMBER(19), "email" VARCHAR2(255), CONSTRAINT "users_pk" PRIMARY KEY ("id"), CONSTRAINT "users_email_uq" UNIQUE ("email"), CONSTRAINT "users_email_ck" CHECK (length("email") > 0))
	// oracle (11g): CREATE TABLE "users" ("id" NUMBER(19), "email" VARCHAR2(255), CONSTRAINT "users_pk" PRIMARY KEY ("id"), CONSTRAINT "users_email_uq" UNIQUE ("email"), CONSTRAINT "users_email_ck" CHECK (length("email") > 0))
}

func Example_queriesDDLAlter() {
	printDialects(func(db *squill.DB) squill.Statement {
		return db.AlterTable("users").
			AddColumn("age", squill.Int32, squill.WithDefault(0), squill.WithNotNull()).
			AlterColumn("age", squill.BigInt)
	})
	// Output:
	// postgresql: ALTER TABLE "users" ADD COLUMN "age" INTEGER DEFAULT 0 NOT NULL, ALTER COLUMN "age" TYPE BIGINT
	// mysql: ALTER TABLE `users` ADD COLUMN `age` INT DEFAULT 0 NOT NULL, MODIFY COLUMN `age` BIGINT
	// sqlite: error: squill: multiple ALTER TABLE actions is not supported by dialect sqlite
	// oracle (12c+): error: squill: multiple ALTER TABLE actions is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: multiple ALTER TABLE actions is not supported by dialect oracle (11g)
}

func Example_queriesDDLIndex() {
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateIndex("users_idx").On("users").
			Columns("active", "id").Descend("id").
			Expressions(squill.Raw("lower(name)")).
			Include("email")
	})
	// Output:
	// postgresql: CREATE INDEX "users_idx" ON "users" ("active", "id" DESC, lower(name)) INCLUDE ("email")
	// mysql: error: squill: index INCLUDE columns is not supported by dialect mysql
	// sqlite: error: squill: index INCLUDE columns is not supported by dialect sqlite
	// oracle (12c+): error: squill: index INCLUDE columns is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: index INCLUDE columns is not supported by dialect oracle (11g)
}

func Example_queriesDDLObjects() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")

	fmt.Println("view:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateView("active_users", db.Select(usersID).From(users).Where(usersActive.Eq(true))).
			OrReplace().WithCheckOption()
	})
	fmt.Println("sequence:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateSequence("users_seq").Start(1).IncrementBy(1).MaxValue(1000).Cycle()
	})
	fmt.Println("schema:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DropSchema("app").IfExists().Cascade()
	})
	// Output:
	// view:
	// postgresql: CREATE OR REPLACE VIEW "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 WITH CHECK OPTION | args=[true]
	// mysql: CREATE OR REPLACE VIEW `active_users` AS SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? WITH CHECK OPTION | args=[true]
	// sqlite: error: squill: CREATE OR REPLACE VIEW is not supported by dialect sqlite
	// oracle (12c+): CREATE OR REPLACE VIEW "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 WITH CHECK OPTION | args=[true]
	// oracle (11g): CREATE OR REPLACE VIEW "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 WITH CHECK OPTION | args=[true]
	// sequence:
	// postgresql: CREATE SEQUENCE "users_seq" START WITH 1 INCREMENT BY 1 MAXVALUE 1000 CYCLE
	// mysql: error: squill: CREATE SEQUENCE is not supported by dialect mysql
	// sqlite: error: squill: CREATE SEQUENCE is not supported by dialect sqlite
	// oracle (12c+): CREATE SEQUENCE "users_seq" START WITH 1 INCREMENT BY 1 MAXVALUE 1000 CYCLE
	// oracle (11g): CREATE SEQUENCE "users_seq" START WITH 1 INCREMENT BY 1 MAXVALUE 1000 CYCLE
	// schema:
	// postgresql: DROP SCHEMA IF EXISTS "app" CASCADE
	// mysql: error: squill: DROP SCHEMA CASCADE is not supported by dialect mysql
	// sqlite: error: squill: DROP SCHEMA CASCADE is not supported by dialect sqlite
	// oracle (12c+): error: squill: DROP SCHEMA CASCADE is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DROP SCHEMA CASCADE is not supported by dialect oracle (11g)
}
