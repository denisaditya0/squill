package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

func Example() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	email := squill.NewField[string](users, "email")

	q := pg.Default.Select(id).From(users).
		Where(email.ILike("%bob%")).
		OrderBy(squill.Desc(id)).
		Limit(10)

	sql, args, err := q.ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE "users"."email" ILIKE $1 ORDER BY "users"."id" DESC LIMIT 10
	// [%bob%]
}

func ExampleTIn() {
	users := squill.TIn("app", "users")
	id := squill.NewField[int64](users, "id")
	sql, _, err := pg.Default.Select(id).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT "app"."users"."id" FROM "app"."users"
}

func ExampleSelectBuilder_Clone() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	base := pg.Default.Select(id).From(users)

	recent := base.Clone().Where(id.Gt(int64(100))).Limit(10)
	older := base.Clone().Where(id.Lte(int64(100))).OrderBy(squill.Desc(id))

	recentSQL, _, err := recent.ToSQL()
	if err != nil {
		panic(err)
	}
	olderSQL, _, err := older.ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(recentSQL)
	fmt.Println(olderSQL)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE "users"."id" > $1 LIMIT 10
	// SELECT "users"."id" FROM "users" WHERE "users"."id" <= $1 ORDER BY "users"."id" DESC
}

func ExampleSelectBuilder_InnerJoin() {
	users := squill.T("users")
	orders := squill.T("orders")
	id := squill.NewField[int64](users, "id")
	userID := squill.NewField[int64](orders, "user_id")

	sql, _, err := pg.Default.
		Select(id, squill.CountStar()).
		From(users).
		InnerJoin(orders, userID.EqField(id)).
		GroupBy(id).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT "users"."id", COUNT(*) FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."id"
}

func ExampleSelectBuilder_InnerJoinUsing() {
	users := squill.T("users")
	orders := squill.T("orders")
	id := squill.NewField[int64](users, "id")

	using, _, err := pg.Default.Select(id).From(users).InnerJoinUsing(orders, "user_id").ToSQL()
	if err != nil {
		panic(err)
	}
	natural, _, err := mysql.Default.Select(id).From(users).NaturalLeftJoin(orders).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(using)
	fmt.Println(natural)
	// Output:
	// SELECT "users"."id" FROM "users" INNER JOIN "orders" USING ("user_id")
	// SELECT `users`.`id` FROM `users` NATURAL LEFT JOIN `orders`
}

func ExampleSelectBuilder_Window() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	active := squill.NewField[bool](users, "active")

	w := squill.Window("w", squill.PartitionBy(active), squill.OrderBy(squill.Desc(id)))
	sql, _, err := pg.Default.
		Select(id, squill.RowNumber().OverNamed("w")).
		From(users).
		Window(w).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT "users"."id", ROW_NUMBER() OVER "w" FROM "users" WINDOW "w" AS (PARTITION BY "users"."active" ORDER BY "users"."id" DESC)
}

func ExampleSelectBuilder_ForUpdateOf() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")

	// The same call renders table targets on PostgreSQL and column targets on
	// Oracle; Oracle additionally supports WAIT n.
	pgSQL, _, err := pg.Default.Select(id).From(users).ForUpdateOf(id).ToSQL()
	if err != nil {
		panic(err)
	}
	oraSQL, _, err := oracle.Default.Select(id).From(users).ForUpdateOf(id).Wait(5).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(pgSQL)
	fmt.Println(oraSQL)
	// Output:
	// SELECT "users"."id" FROM "users" FOR UPDATE OF "users"
	// SELECT "users"."id" FROM "users" FOR UPDATE OF "users"."id" WAIT 5
}

func ExampleSelectBuilder_WithTies() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")

	sql, _, err := pg.Default.Select(id).From(users).
		OrderBy(squill.Desc(id)).
		Limit(3).
		WithTies().
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT "users"."id" FROM "users" ORDER BY "users"."id" DESC FETCH FIRST 3 ROWS WITH TIES
}

func ExampleRegexMatch() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")
	sql, args, err := pg.Default.Select(id).From(users).
		Where(squill.RegexMatch(name, "^a")).
		ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	fmt.Println(args)
	// Output:
	// SELECT "users"."id" FROM "users" WHERE ("users"."name" ~ $1)
	// [^a]
}

func ExampleScalar() {
	users := squill.T("users")
	orders := squill.T("orders")
	id := squill.NewField[int64](users, "id")
	orderUser := squill.NewField[int64](orders, "user_id")

	orderCount := squill.Scalar[int64](
		pg.Default.Select(squill.CountStar()).From(orders).Where(orderUser.EqField(id)),
	)
	sql, _, err := pg.Default.Select(id, squill.As(orderCount, "order_count")).From(users).ToSQL()
	if err != nil {
		panic(err)
	}
	fmt.Println(sql)
	// Output:
	// SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "order_count" FROM "users"
}
