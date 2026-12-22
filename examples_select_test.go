package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesSelectInto() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersName := squill.NewField[string](users, "name")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersID, usersName).From(users).Into("users_copy")
	})
	// Output:
	// postgresql: SELECT "users"."id", "users"."name" INTO "users_copy" FROM "users"
	// mysql: error: squill: SELECT ... INTO is not supported by dialect mysql
	// sqlite: error: squill: SELECT ... INTO is not supported by dialect sqlite
	// oracle (12c+): error: squill: SELECT ... INTO is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: SELECT ... INTO is not supported by dialect oracle (11g)
}

func Example_queriesSelectGrouping() {
	users := squill.T("users")
	usersActive := squill.NewField[bool](users, "active")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersActive, squill.CountStar(), squill.Grouping(usersActive)).
			From(users).GroupBy(usersActive).Rollup(usersActive)
	})
	// Output:
	// postgresql: SELECT "users"."active", COUNT(*), GROUPING("users"."active") FROM "users" GROUP BY "users"."active", ROLLUP ("users"."active")
	// mysql: SELECT `users`.`active`, COUNT(*), GROUPING(`users`.`active`) FROM `users` GROUP BY `users`.`active`, ROLLUP (`users`.`active`)
	// sqlite: error: squill: GROUPING() is not supported by dialect sqlite
	// oracle (12c+): SELECT "users"."active", COUNT(*), GROUPING("users"."active") FROM "users" GROUP BY "users"."active", ROLLUP ("users"."active")
	// oracle (11g): SELECT "users"."active", COUNT(*), GROUPING("users"."active") FROM "users" GROUP BY "users"."active", ROLLUP ("users"."active")
}

func Example_queriesSelectSubqueries() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		count := squill.Scalar[int64](
			db.Select(squill.CountStar()).From(orders).Where(ordersUserID.EqField(usersID)),
		)
		return db.Select(usersID, squill.As(count, "orders")).From(users).
			Where(squill.Exists(db.Select(squill.Raw("1")).From(orders).Where(ordersUserID.EqField(usersID))))
	})
	// Output:
	// postgresql: SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "orders" FROM "users" WHERE EXISTS (SELECT 1 FROM "orders" WHERE "orders"."user_id" = "users"."id")
	// mysql: SELECT `users`.`id`, (SELECT COUNT(*) FROM `orders` WHERE `orders`.`user_id` = `users`.`id`) AS `orders` FROM `users` WHERE EXISTS (SELECT 1 FROM `orders` WHERE `orders`.`user_id` = `users`.`id`)
	// sqlite: SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "orders" FROM "users" WHERE EXISTS (SELECT 1 FROM "orders" WHERE "orders"."user_id" = "users"."id")
	// oracle (12c+): SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "orders" FROM "users" WHERE EXISTS (SELECT 1 FROM "orders" WHERE "orders"."user_id" = "users"."id")
	// oracle (11g): SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "orders" FROM "users" WHERE EXISTS (SELECT 1 FROM "orders" WHERE "orders"."user_id" = "users"."id")
}
