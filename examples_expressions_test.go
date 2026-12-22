package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesExprExtract() {
	orders := squill.T("orders")
	ordersID := squill.NewField[int64](orders, "id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(
			squill.Extract(squill.ExtractYear, ordersID),
			squill.Extract(squill.ExtractHour, ordersID),
		).From(orders)
	})
	// Output:
	// postgresql: SELECT EXTRACT(YEAR FROM "orders"."id"), EXTRACT(HOUR FROM "orders"."id") FROM "orders"
	// mysql: SELECT EXTRACT(YEAR FROM `orders`.`id`), EXTRACT(HOUR FROM `orders`.`id`) FROM `orders`
	// sqlite: error: squill: EXTRACT(field FROM ...) is not supported by dialect sqlite
	// oracle (12c+): SELECT EXTRACT(YEAR FROM "orders"."id"), EXTRACT(HOUR FROM "orders"."id") FROM "orders"
	// oracle (11g): SELECT EXTRACT(YEAR FROM "orders"."id"), EXTRACT(HOUR FROM "orders"."id") FROM "orders"
}

func Example_queriesExprWindow() {
	orders := squill.T("orders")
	ordersID := squill.NewField[int64](orders, "id")
	ordersTotal := squill.NewField[float64](orders, "total")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		w := squill.Window("w", squill.PartitionBy(ordersUserID))
		return db.Select(
			squill.Sum(ordersTotal).Over(
				squill.PartitionBy(ordersUserID),
				squill.OrderBy(squill.Asc(ordersID)),
				squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
				squill.ExcludeCurrentRow(),
			),
		).From(orders).Window(w)
	})
	// Output:
	// postgresql: SELECT SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE CURRENT ROW) FROM "orders" WINDOW "w" AS (PARTITION BY "orders"."user_id")
	// mysql: error: squill: window frame EXCLUDE is not supported by dialect mysql
	// sqlite: SELECT SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE CURRENT ROW) FROM "orders" WINDOW "w" AS (PARTITION BY "orders"."user_id")
	// oracle (12c+): error: squill: window frame EXCLUDE is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: window frame EXCLUDE is not supported by dialect oracle (11g)
}
