package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

func Example_queriesSetOpVariants() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	fmt.Println("intersect:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Intersect(
			db.Select(usersID).From(users),
			db.Select(ordersUserID).From(orders),
		).OrderBy(squill.Asc(usersID))
	})
	fmt.Println("except:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Except(
			db.Select(usersID).From(users),
			db.Select(ordersUserID).From(orders),
		).OrderBy(squill.Asc(usersID))
	})
	fmt.Println("parenthesized:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.UnionAll(
			db.Select(usersID).From(users).Where(usersActive.Eq(true)),
			db.Select(ordersUserID).From(orders),
		).Parenthesized()
	})
	// Output:
	// intersect:
	// postgresql: SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// mysql: SELECT `users`.`id` FROM `users` INTERSECT SELECT `orders`.`user_id` FROM `orders` ORDER BY `users`.`id` ASC
	// sqlite: SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// oracle (12c+): SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// oracle (11g): SELECT "users"."id" FROM "users" INTERSECT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// except:
	// postgresql: SELECT "users"."id" FROM "users" EXCEPT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// mysql: SELECT `users`.`id` FROM `users` EXCEPT SELECT `orders`.`user_id` FROM `orders` ORDER BY `users`.`id` ASC
	// sqlite: SELECT "users"."id" FROM "users" EXCEPT SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// oracle (12c+): SELECT "users"."id" FROM "users" MINUS SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// oracle (11g): SELECT "users"."id" FROM "users" MINUS SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC
	// parenthesized:
	// postgresql: (SELECT "users"."id" FROM "users" WHERE "users"."active" = $1) UNION ALL (SELECT "orders"."user_id" FROM "orders") | args=[true]
	// mysql: (SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ?) UNION ALL (SELECT `orders`.`user_id` FROM `orders`) | args=[true]
	// sqlite: error: squill: parenthesized set-op branches is not supported by dialect sqlite
	// oracle (12c+): (SELECT "users"."id" FROM "users" WHERE "users"."active" = :1) UNION ALL (SELECT "orders"."user_id" FROM "orders") | args=[true]
	// oracle (11g): (SELECT "users"."id" FROM "users" WHERE "users"."active" = :1) UNION ALL (SELECT "orders"."user_id" FROM "orders") | args=[true]
}

func Example_queriesValuesStatement() {
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Values([]any{int64(1), "a"}, []any{int64(2), "b"})
	})
	// Output:
	// postgresql: VALUES ($1, $2), ($3, $4) | args=[1 a 2 b]
	// mysql: VALUES ROW(?, ?), ROW(?, ?) | args=[1 a 2 b]
	// sqlite: VALUES (?, ?), (?, ?) | args=[1 a 2 b]
	// oracle (12c+): error: squill: VALUES statement is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: VALUES statement is not supported by dialect oracle (11g)
}
