package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesAggregateFilter() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")
	ordersTotal := squill.NewField[float64](orders, "total")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(
			usersActive,
			squill.CountStar().Filter(usersActive.Eq(true)),
			squill.Sum(ordersTotal),
		).From(users).InnerJoin(orders, ordersUserID.EqField(usersID)).GroupBy(usersActive)
	})
	// Output:
	// postgresql: SELECT "users"."active", COUNT(*) FILTER (WHERE "users"."active" = $1), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" | args=[true]
	// mysql: SELECT `users`.`active`, COUNT(CASE WHEN `users`.`active` = ? THEN 1 END), SUM(`orders`.`total`) FROM `users` INNER JOIN `orders` ON `orders`.`user_id` = `users`.`id` GROUP BY `users`.`active` | args=[true]
	// sqlite: SELECT "users"."active", COUNT(*) FILTER (WHERE "users"."active" = ?), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" | args=[true]
	// oracle (12c+): SELECT "users"."active", COUNT(CASE WHEN "users"."active" = :1 THEN 1 END), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" | args=[true]
	// oracle (11g): SELECT "users"."active", COUNT(CASE WHEN "users"."active" = :1 THEN 1 END), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" | args=[true]
}

func Example_queriesStringAgg() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersName := squill.NewField[string](users, "name")
	usersActive := squill.NewField[bool](users, "active")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersActive, squill.StringAgg(usersName, ",").OrderBy(squill.Asc(usersID))).
			From(users).GroupBy(usersActive)
	})
	// Output:
	// postgresql: SELECT "users"."active", STRING_AGG("users"."name", $1 ORDER BY "users"."id" ASC) FROM "users" GROUP BY "users"."active" | args=[,]
	// mysql: SELECT `users`.`active`, GROUP_CONCAT(`users`.`name` ORDER BY `users`.`id` ASC SEPARATOR ',') FROM `users` GROUP BY `users`.`active`
	// sqlite: SELECT "users"."active", GROUP_CONCAT("users"."name", ? ORDER BY "users"."id" ASC) FROM "users" GROUP BY "users"."active" | args=[,]
	// oracle (12c+): SELECT "users"."active", LISTAGG("users"."name", ',') WITHIN GROUP (ORDER BY "users"."id" ASC) FROM "users" GROUP BY "users"."active"
	// oracle (11g): SELECT "users"."active", LISTAGG("users"."name", ',') WITHIN GROUP (ORDER BY "users"."id" ASC) FROM "users" GROUP BY "users"."active"
}

func Example_queriesPercentile() {
	orders := squill.T("orders")
	ordersTotal := squill.NewField[float64](orders, "total")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(squill.PercentileCont(0.5, ordersTotal)).From(orders)
	})
	// Output:
	// postgresql: SELECT PERCENTILE_CONT($1) WITHIN GROUP (ORDER BY "orders"."total") FROM "orders" | args=[0.5]
	// mysql: error: squill: WITHIN GROUP (ORDER BY ...) is not supported by dialect mysql
	// sqlite: error: squill: WITHIN GROUP (ORDER BY ...) is not supported by dialect sqlite
	// oracle (12c+): SELECT PERCENTILE_CONT(:1) WITHIN GROUP (ORDER BY "orders"."total") FROM "orders" | args=[0.5]
	// oracle (11g): SELECT PERCENTILE_CONT(:1) WITHIN GROUP (ORDER BY "orders"."total") FROM "orders" | args=[0.5]
}

func Example_queriesWindowFunctions() {
	orders := squill.T("orders")
	ordersID := squill.NewField[int64](orders, "id")
	ordersTotal := squill.NewField[float64](orders, "total")

	printDialects(func(db *squill.DB) squill.Statement {
		win := squill.OrderBy(squill.Asc(ordersID))
		return db.Select(
			squill.RowNumber().Over(win),
			squill.Rank().Over(win),
			squill.DenseRank().Over(win),
			squill.CumeDist().Over(win),
			squill.PercentRank().Over(win),
			squill.Lag(ordersTotal).Over(win),
			squill.Lead(ordersTotal).Over(win),
		).From(orders)
	})
	// Output:
	// postgresql: SELECT ROW_NUMBER() OVER (ORDER BY "orders"."id" ASC), RANK() OVER (ORDER BY "orders"."id" ASC), DENSE_RANK() OVER (ORDER BY "orders"."id" ASC), CUME_DIST() OVER (ORDER BY "orders"."id" ASC), PERCENT_RANK() OVER (ORDER BY "orders"."id" ASC), LAG("orders"."total") OVER (ORDER BY "orders"."id" ASC), LEAD("orders"."total") OVER (ORDER BY "orders"."id" ASC) FROM "orders"
	// mysql: SELECT ROW_NUMBER() OVER (ORDER BY `orders`.`id` ASC), RANK() OVER (ORDER BY `orders`.`id` ASC), DENSE_RANK() OVER (ORDER BY `orders`.`id` ASC), CUME_DIST() OVER (ORDER BY `orders`.`id` ASC), PERCENT_RANK() OVER (ORDER BY `orders`.`id` ASC), LAG(`orders`.`total`) OVER (ORDER BY `orders`.`id` ASC), LEAD(`orders`.`total`) OVER (ORDER BY `orders`.`id` ASC) FROM `orders`
	// sqlite: SELECT ROW_NUMBER() OVER (ORDER BY "orders"."id" ASC), RANK() OVER (ORDER BY "orders"."id" ASC), DENSE_RANK() OVER (ORDER BY "orders"."id" ASC), CUME_DIST() OVER (ORDER BY "orders"."id" ASC), PERCENT_RANK() OVER (ORDER BY "orders"."id" ASC), LAG("orders"."total") OVER (ORDER BY "orders"."id" ASC), LEAD("orders"."total") OVER (ORDER BY "orders"."id" ASC) FROM "orders"
	// oracle (12c+): SELECT ROW_NUMBER() OVER (ORDER BY "orders"."id" ASC), RANK() OVER (ORDER BY "orders"."id" ASC), DENSE_RANK() OVER (ORDER BY "orders"."id" ASC), CUME_DIST() OVER (ORDER BY "orders"."id" ASC), PERCENT_RANK() OVER (ORDER BY "orders"."id" ASC), LAG("orders"."total") OVER (ORDER BY "orders"."id" ASC), LEAD("orders"."total") OVER (ORDER BY "orders"."id" ASC) FROM "orders"
	// oracle (11g): SELECT ROW_NUMBER() OVER (ORDER BY "orders"."id" ASC), RANK() OVER (ORDER BY "orders"."id" ASC), DENSE_RANK() OVER (ORDER BY "orders"."id" ASC), CUME_DIST() OVER (ORDER BY "orders"."id" ASC), PERCENT_RANK() OVER (ORDER BY "orders"."id" ASC), LAG("orders"."total") OVER (ORDER BY "orders"."id" ASC), LEAD("orders"."total") OVER (ORDER BY "orders"."id" ASC) FROM "orders"
}
