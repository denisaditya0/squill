package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

func TestScalarSubquery(t *testing.T) {
	// Correlated scalar subquery in a projection with an alias.
	countOrders := pg.Default.Select(squill.CountStar()).From(orders).Where(ordersUserID.EqField(usersID))
	check(t, "scalar projection correlated pg",
		pg.Default.Select(usersID, squill.As(squill.Scalar[int64](countOrders), "order_count")).From(users),
		`SELECT "users"."id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "order_count" FROM "users"`, nil)

	// Scalar subquery predicate with a bound argument inside.
	maxTotal := pg.Default.Select(squill.Max(ordersTotal)).From(orders).Where(ordersUserID.EqField(usersID))
	check(t, "scalar predicate pg",
		pg.Default.Select(usersID).From(users).Where(squill.Scalar[int64](maxTotal).Gt(int64(10))),
		`SELECT "users"."id" FROM "users" WHERE (SELECT MAX("orders"."total") FROM "orders" WHERE "orders"."user_id" = "users"."id") > $1`,
		[]any{int64(10)})

	// EqExpr composes a scalar subquery with a typed field.
	check(t, "scalar eqexpr pg",
		pg.Default.Select(usersID).From(users).Where(usersID.EqExpr(squill.Scalar[int64](
			pg.Default.Select(squill.Max(ordersUserID)).From(orders).Where(ordersTotal.Lt(int64(20)))))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = (SELECT MAX("orders"."user_id") FROM "orders" WHERE "orders"."total" < $1)`,
		[]any{int64(20)})

	// Scalar subquery in UPDATE SET combined with a WHERE bind (ordering).
	latestTotal := pg.Default.Select(squill.Max(ordersTotal)).From(orders).Where(ordersUserID.EqField(usersID)).Limit(1)
	check(t, "scalar update set pg",
		pg.Default.Update(users).Set("id", squill.Scalar[int64](latestTotal)).Where(usersID.Eq(int64(7))),
		`UPDATE "users" SET "id" = (SELECT MAX("orders"."total") FROM "orders" WHERE "orders"."user_id" = "users"."id" LIMIT 1) WHERE "users"."id" = $1`,
		[]any{int64(7)})

	// Scalar subquery in INSERT VALUES: subquery binds come before later values.
	check(t, "scalar insert values mysql",
		mysql.Default.InsertInto(users).Columns("id", "name").Values(
			squill.Scalar[int64](mysql.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(5))).Limit(1)),
			"x",
		),
		"INSERT INTO `users` (`id`, `name`) VALUES ((SELECT `orders`.`user_id` FROM `orders` WHERE `orders`.`total` > ? LIMIT 1), ?)",
		[]any{int64(5), "x"})
}

func TestDeeplyNestedSubqueryPlaceholders(t *testing.T) {
	inner := pg.Default.Select(ordersUserID).From(orders).
		Where(ordersTotal.Lt(int64(99))).Limit(3)
	mid := pg.Default.Select(ordersUserID).From(orders).
		Where(ordersTotal.Gt(int64(10)), ordersUserID.InQuery(inner)).
		Limit(2).Offset(1)
	outer := pg.Default.Select(usersID).From(users).
		Where(usersName.ILike("%a%"), usersID.InQuery(mid), usersActive.Eq(true))

	check(t, "three-level paginated subqueries pg", outer,
		`SELECT "users"."id" FROM "users" WHERE "users"."name" ILIKE $1 AND "users"."id" IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > $2 AND "orders"."user_id" IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" < $3 LIMIT 3) LIMIT 2 OFFSET 1) AND "users"."active" = $4`,
		[]any{"%a%", int64(10), int64(99), true})

	innerO := oracle.V11.Select(ordersUserID).From(orders).Where(ordersTotal.Lt(int64(99))).Limit(3)
	midO := oracle.V11.Select(ordersUserID).From(orders).
		Where(ordersTotal.Gt(int64(10)), ordersUserID.InQuery(innerO)).Limit(2)
	outerO := oracle.V11.Select(usersID).From(users).
		Where(usersID.InQuery(midO), usersActive.Eq(true))
	check(t, "three-level paginated subqueries oracle11", outerO,
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT * FROM (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > :1 AND "orders"."user_id" IN (SELECT * FROM (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" < :2) sqlb_w WHERE ROWNUM <= 3)) sqlb_w WHERE ROWNUM <= 2) AND "users"."active" = :3`,
		[]any{int64(10), int64(99), true})
}

func TestNestedCTEUnionAndJoin(t *testing.T) {
	// CTE binds come first, then outer WHERE binds, then nested subquery binds.
	cte := pg.Default.With("big_orders", pg.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(100))))
	q := pg.Default.Select(usersID).From(users).
		Where(usersActive.Eq(true), usersID.NotInQuery(
			pg.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Lt(int64(5))))).
		With(cte)
	check(t, "cte with nested not-in pg", q,
		`WITH "big_orders" AS (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > $1) SELECT "users"."id" FROM "users" WHERE "users"."active" = $2 AND "users"."id" NOT IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" < $3)`,
		[]any{int64(100), true, int64(5)})

	// Set operation (with its own binds) used as an IN subquery.
	sub := mysql.Default.UnionAll(
		mysql.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(5))),
		mysql.Default.Select(ordersUserID).From(orders).Where(ordersTotal.Lt(int64(1))),
	)
	check(t, "union in subquery mysql",
		mysql.Default.Select(usersID).From(users).Where(usersID.InQuery(sub)),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`id` IN (SELECT `orders`.`user_id` FROM `orders` WHERE `orders`.`total` > ? UNION ALL SELECT `orders`.`user_id` FROM `orders` WHERE `orders`.`total` < ?)",
		[]any{int64(5), int64(1)})

	// Derived table in a LEFT JOIN with a typed alias reference.
	derived := pg.Default.Select(ordersUserID, ordersTotal).From(orders).Where(ordersTotal.Gt(int64(5)))
	o := squill.T("o")
	oUser := squill.NewField[int64](o, "user_id")
	oTotal := squill.NewField[int64](o, "total")
	check(t, "join derived table typed alias pg",
		pg.Default.Select(usersID, oTotal).From(users).
			LeftJoin(squill.Subquery(derived, "o"), oUser.EqField(usersID)).
			Where(oTotal.Gt(int64(1))),
		`SELECT "users"."id", "o"."total" FROM "users" LEFT JOIN (SELECT "orders"."user_id", "orders"."total" FROM "orders" WHERE "orders"."total" > $1) AS "o" ON "o"."user_id" = "users"."id" WHERE "o"."total" > $2`,
		[]any{int64(5), int64(1)})

	// Correlated EXISTS inside a CASE projection.
	check(t, "exists in case projection pg",
		pg.Default.Select(squill.NewCase[int64](nil).
			When(squill.Exists(pg.Default.Select(ordersID).From(orders).Where(ordersUserID.EqField(usersID))), int64(1)).
			Else(int64(0))).From(users),
		`SELECT CASE WHEN EXISTS (SELECT "orders"."id" FROM "orders" WHERE "orders"."user_id" = "users"."id") THEN $1 ELSE $2 END FROM "users"`,
		[]any{int64(1), int64(0)})
}

func TestNestedQueryInReturning(t *testing.T) {
	// RETURNING renders its own columns unqualified, but a nested subquery must
	// stay qualified (both its own table and correlated outer table).
	q := pg.Default.InsertInto(users).Columns("name").Values("bob").
		Returning(
			usersID,
			squill.As(squill.Scalar[int64](
				pg.Default.Select(squill.CountStar()).From(orders).Where(ordersUserID.EqField(usersID)),
			), "order_count"),
		)
	check(t, "returning with nested scalar subquery pg", q,
		`INSERT INTO "users" ("name") VALUES ($1) RETURNING "id", (SELECT COUNT(*) FROM "orders" WHERE "orders"."user_id" = "users"."id") AS "order_count"`,
		[]any{"bob"})
}

func TestNilSubqueryErrors(t *testing.T) {
	expectErrContains(t, "exists nil",
		pg.Default.Select(usersID).From(users).Where(squill.Exists(nil)),
		"EXISTS requires a non-nil subquery")
	expectErrContains(t, "not exists nil",
		pg.Default.Select(usersID).From(users).Where(squill.NotExists(nil)),
		"EXISTS requires a non-nil subquery")
	expectErrContains(t, "in query nil",
		pg.Default.Select(usersID).From(users).Where(usersID.InQuery(nil)),
		"IN subquery requires a non-nil subquery")
	expectErrContains(t, "not in query nil",
		pg.Default.Select(usersID).From(users).Where(usersID.NotInQuery(nil)),
		"IN subquery requires a non-nil subquery")
	expectErrContains(t, "scalar nil",
		pg.Default.Select(usersID).From(users).Where(squill.Scalar[int64](nil).Gt(int64(1))),
		"unsupported expression type")
}
