package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

// TestJoinCallOrderIndependence pins that joins are appended to their own slice
// and always render between FROM and WHERE, in call order, no matter when they
// were requested relative to Where/OrderBy/Limit/locking.
func TestJoinCallOrderIndependence(t *testing.T) {
	u2 := users.As("u2")
	u2ID := squill.NewField[int64](u2, "id")

	q := pg.Default.
		Select(usersID, ordersTotal).
		Limit(10).
		Offset(2).
		OrderBy(squill.Asc(usersID)).
		Where(usersActive.Eq(true)).
		InnerJoin(orders, ordersUserID.EqField(usersID)).
		LeftJoin(u2, u2ID.EqField(usersID)).
		ForUpdate().
		From(users)

	check(t, "join call order pg", q,
		`SELECT "users"."id", "orders"."total" FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" LEFT JOIN "users" AS "u2" ON "u2"."id" = "users"."id" WHERE "users"."active" = $1 ORDER BY "users"."id" ASC LIMIT 10 OFFSET 2 FOR UPDATE`,
		[]any{true})

	check(t, "join call order sqlite placeholders", sqlite.Default.
		Select(usersID).
		Where(usersActive.Eq(true)).
		InnerJoin(orders, ordersUserID.EqField(usersID)).
		OrderBy(squill.Asc(usersID)).
		From(users),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" WHERE "users"."active" = ? ORDER BY "users"."id" ASC`,
		[]any{true})
}

func TestJoinVariants(t *testing.T) {
	check(t, "join using pg", pg.Default.Select(usersID).From(users).InnerJoinUsing(orders, "user_id", "id"),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders" USING ("user_id", "id")`, nil)

	check(t, "left join using mysql", mysql.Default.Select(usersID).From(users).LeftJoinUsing(orders, "user_id"),
		"SELECT `users`.`id` FROM `users` LEFT JOIN `orders` USING (`user_id`)", nil)

	check(t, "natural left join pg", pg.Default.Select(usersID).From(users).NaturalLeftJoin(orders),
		`SELECT "users"."id" FROM "users" NATURAL LEFT JOIN "orders"`, nil)

	check(t, "join without on is plain join", pg.Default.Select(usersID).From(users).InnerJoin(orders),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders"`, nil)

	// Mixed forms keep insertion order and each renders its own clause form.
	check(t, "mixed join forms", pg.Default.Select(usersID).From(users).
		InnerJoin(orders, ordersUserID.EqField(usersID)).
		NaturalJoin(users.As("u2")).
		CrossJoin(users.As("u3")),
		`SELECT "users"."id" FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" NATURAL INNER JOIN "users" AS "u2" CROSS JOIN "users" AS "u3"`, nil)

	expectErrContains(t, "join using requires columns", pg.Default.Select(usersID).From(users).InnerJoinUsing(orders),
		"USING requires at least one column")
}
