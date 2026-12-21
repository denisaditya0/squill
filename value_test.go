package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

func TestValuePredicatesAndArithmetic(t *testing.T) {
	gross := squill.Mul(squill.Add(ordersTotal, squill.Val(int64(10))), squill.Val(int64(2)))
	check(t, "arithmetic and between pg", pg.Default.
		Select(ordersID, squill.As(gross, "gross")).
		From(orders).
		Where(
			ordersTotal.Between(int64(1), int64(100)),
			squill.Div(ordersTotal, squill.Val(int64(3))).Gt(int64(0)),
		),
		`SELECT "orders"."id", (("orders"."total" + $1) * $2) AS "gross" FROM "orders" WHERE "orders"."total" BETWEEN $3 AND $4 AND ("orders"."total" / $5) > $6`,
		[]any{int64(10), int64(2), int64(1), int64(100), int64(3), int64(0)})

	check(t, "sub and mod", pg.Default.
		Select(squill.Sub(ordersTotal, squill.Val(int64(1))), squill.Mod(ordersTotal, squill.Val(int64(2)))).
		From(orders),
		`SELECT ("orders"."total" - $1), ("orders"."total" % $2) FROM "orders"`,
		[]any{int64(1), int64(2)})
}

func TestNotLikeAndNotBetween(t *testing.T) {
	q := func(d squill.Dialect) query {
		return squill.New(d).Select(usersID).From(users).Where(
			usersName.NotILike("%a%"),
			usersName.NotLike("%b%"),
			usersID.NotBetween(int64(1), int64(5)),
		)
	}

	check(t, "pg not-predicates", q(squill.Postgres),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" NOT ILIKE $1 AND "users"."name" NOT LIKE $2 AND "users"."id" NOT BETWEEN $3 AND $4`,
		[]any{"%a%", "%b%", int64(1), int64(5)})

	check(t, "mysql not-predicates", q(squill.MySQL),
		"SELECT `users`.`id` FROM `users` WHERE LOWER(`users`.`name`) NOT LIKE LOWER(?) AND `users`.`name` NOT LIKE ? AND `users`.`id` NOT BETWEEN ? AND ?",
		[]any{"%a%", "%b%", int64(1), int64(5)})
}

func TestRawValue(t *testing.T) {
	expr := squill.RawValue[int64](`COALESCE("meta"->>'n', '0')::bigint`)
	check(t, "raw value predicate", pg.Default.
		Select(usersID).From(users).Where(expr.Gt(int64(5))),
		`SELECT "users"."id" FROM "users" WHERE COALESCE("meta"->>'n', '0')::bigint > $1`,
		[]any{int64(5)})

	withArgs := squill.RawValue[int64]("greatest(?, ?)", 1, 2)
	check(t, "raw value args", pg.Default.
		Select(withArgs).From(users).Where(withArgs.Eq(int64(2))),
		`SELECT greatest($1, $2) FROM "users" WHERE greatest($3, $4) = $5`,
		[]any{1, 2, 1, 2, int64(2)})

	// RawValue keeps the same placeholder-mismatch safety as Raw.
	_, _, err := pg.Default.Select(squill.RawValue[int64]("greatest(?, ?)", 1)).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "placeholder") {
		t.Fatalf("expected placeholder mismatch error, got %v", err)
	}
}

func TestNilValueErrors(t *testing.T) {
	var empty squill.Value[int64]
	_, _, err := pg.Default.Select(empty).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "nil Value") {
		t.Fatalf("expected nil Value error, got %v", err)
	}
}

func TestValFunctionArgsBound(t *testing.T) {
	// mysql placeholder check to confirm Val follows the factory's dialect.
	check(t, "val mysql", mysql.Default.Select(squill.Val("x"), usersID).From(users),
		"SELECT ?, `users`.`id` FROM `users`", []any{"x"})
}
