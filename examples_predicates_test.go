package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesPredicates() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersName := squill.NewField[string](users, "name")
	usersActive := squill.NewField[bool](users, "active")

	printDialects(func(db *squill.DB) squill.Statement {
		c := squill.NewCase[int64](usersActive).When(true, int64(1)).Else(int64(0))
		return db.Select(
			usersID,
			c,
			squill.CastType[int64](squill.Raw("'1'"), squill.Int32),
		).From(users).Where(
			usersName.Like("a%"),
			usersID.In(int64(1), int64(2), int64(3)),
			usersName.IsDistinctFrom("x"),
		)
	})
	// Output:
	// postgresql: SELECT "users"."id", CASE "users"."active" WHEN $1 THEN $2 ELSE $3 END, CAST('1' AS INTEGER) FROM "users" WHERE "users"."name" LIKE $4 AND "users"."id" IN ($5, $6, $7) AND "users"."name" IS DISTINCT FROM $8 | args=[true 1 0 a% 1 2 3 x]
	// mysql: SELECT `users`.`id`, CASE `users`.`active` WHEN ? THEN ? ELSE ? END, CAST('1' AS INT) FROM `users` WHERE `users`.`name` LIKE ? AND `users`.`id` IN (?, ?, ?) AND NOT (`users`.`name` <=> ?) | args=[true 1 0 a% 1 2 3 x]
	// sqlite: SELECT "users"."id", CASE "users"."active" WHEN ? THEN ? ELSE ? END, CAST('1' AS INTEGER) FROM "users" WHERE "users"."name" LIKE ? AND "users"."id" IN (?, ?, ?) AND "users"."name" IS DISTINCT FROM ? | args=[true 1 0 a% 1 2 3 x]
	// oracle (12c+): SELECT "users"."id", CASE "users"."active" WHEN :1 THEN :2 ELSE :3 END, CAST('1' AS NUMBER(10)) FROM "users" WHERE "users"."name" LIKE :4 AND "users"."id" IN (:5, :6, :7) AND ("users"."name" <> :8 OR ("users"."name" IS NULL AND :9 IS NOT NULL) OR ("users"."name" IS NOT NULL AND :10 IS NULL)) | args=[true 1 0 a% 1 2 3 x x x]
	// oracle (11g): SELECT "users"."id", CASE "users"."active" WHEN :1 THEN :2 ELSE :3 END, CAST('1' AS NUMBER(10)) FROM "users" WHERE "users"."name" LIKE :4 AND "users"."id" IN (:5, :6, :7) AND ("users"."name" <> :8 OR ("users"."name" IS NULL AND :9 IS NOT NULL) OR ("users"."name" IS NOT NULL AND :10 IS NULL)) | args=[true 1 0 a% 1 2 3 x x x]
}

func Example_queriesQuantified() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersID).From(users).
			Where(squill.Any(usersID, ">", db.Select(ordersUserID).From(orders)))
	})
	// Output:
	// postgresql: SELECT "users"."id" FROM "users" WHERE "users"."id" > ANY (SELECT "orders"."user_id" FROM "orders")
	// mysql: SELECT `users`.`id` FROM `users` WHERE `users`.`id` > ANY (SELECT `orders`.`user_id` FROM `orders`)
	// sqlite: error: squill: ANY / ALL / SOME is not supported by dialect sqlite
	// oracle (12c+): SELECT "users"."id" FROM "users" WHERE "users"."id" > ANY (SELECT "orders"."user_id" FROM "orders")
	// oracle (11g): SELECT "users"."id" FROM "users" WHERE "users"."id" > ANY (SELECT "orders"."user_id" FROM "orders")
}

func Example_queriesRowValues() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersName := squill.NewField[string](users, "name")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersID).From(users).Where(
			squill.Row(usersID, usersName).In(
				squill.RowVals(int64(1), "a"),
				squill.RowVals(int64(2), "b"),
			),
		)
	})
	// Output:
	// postgresql: SELECT "users"."id" FROM "users" WHERE ("users"."id", "users"."name") IN (($1, $2), ($3, $4)) | args=[1 a 2 b]
	// mysql: SELECT `users`.`id` FROM `users` WHERE (`users`.`id`, `users`.`name`) IN ((?, ?), (?, ?)) | args=[1 a 2 b]
	// sqlite: SELECT "users"."id" FROM "users" WHERE ("users"."id", "users"."name") IN ((?, ?), (?, ?)) | args=[1 a 2 b]
	// oracle (12c+): error: squill: row value comparisons is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: row value comparisons is not supported by dialect oracle (11g)
}
