package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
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
