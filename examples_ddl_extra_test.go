package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

func Example_queriesDDLTableOps() {
	users := squill.T("users")

	fmt.Println("truncate:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Truncate("users")
	})
	fmt.Println("dropTable:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DropTable("users").IfExists().Cascade()
	})
	fmt.Println("dropIndex:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DropIndex("users_idx").IfExists().On("users")
	})
	_ = users
	// Output:
	// truncate:
	// postgresql: TRUNCATE TABLE "users"
	// mysql: TRUNCATE TABLE `users`
	// sqlite: error: squill: TRUNCATE TABLE is not supported by dialect sqlite
	// oracle (12c+): TRUNCATE TABLE "users"
	// oracle (11g): TRUNCATE TABLE "users"
	// dropTable:
	// postgresql: DROP TABLE IF EXISTS "users" CASCADE
	// mysql: error: squill: DROP TABLE CASCADE is not supported by dialect mysql
	// sqlite: error: squill: DROP TABLE CASCADE is not supported by dialect sqlite
	// oracle (12c+): error: squill: DROP TABLE IF EXISTS is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DROP TABLE IF EXISTS is not supported by dialect oracle (11g)
	// dropIndex:
	// postgresql: DROP INDEX IF EXISTS "users_idx"
	// mysql: error: squill: DROP INDEX IF EXISTS is not supported by dialect mysql
	// sqlite: DROP INDEX IF EXISTS "users_idx"
	// oracle (12c+): error: squill: DROP INDEX IF EXISTS is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DROP INDEX IF EXISTS is not supported by dialect oracle (11g)
}

func Example_queriesDDLObjectOps() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")

	fmt.Println("ctas:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateTableAs("active_users", db.Select(usersID).From(users).Where(usersActive.Eq(true)))
	})
	fmt.Println("dropView:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DropView("v").IfExists()
	})
	fmt.Println("dropSequence:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DropSequence("s").IfExists()
	})
	// Output:
	// ctas:
	// postgresql: CREATE TABLE "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 | args=[true]
	// mysql: CREATE TABLE `active_users` AS SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? | args=[true]
	// sqlite: CREATE TABLE "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = ? | args=[true]
	// oracle (12c+): CREATE TABLE "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 | args=[true]
	// oracle (11g): CREATE TABLE "active_users" AS SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 | args=[true]
	// dropView:
	// postgresql: DROP VIEW IF EXISTS "v"
	// mysql: DROP VIEW IF EXISTS `v`
	// sqlite: DROP VIEW IF EXISTS "v"
	// oracle (12c+): error: squill: DROP VIEW IF EXISTS is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DROP VIEW IF EXISTS is not supported by dialect oracle (11g)
	// dropSequence:
	// postgresql: DROP SEQUENCE IF EXISTS "s"
	// mysql: error: squill: DROP SEQUENCE IF EXISTS is not supported by dialect mysql
	// sqlite: error: squill: DROP SEQUENCE IF EXISTS is not supported by dialect sqlite
	// oracle (12c+): error: squill: DROP SEQUENCE IF EXISTS is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DROP SEQUENCE IF EXISTS is not supported by dialect oracle (11g)
}
