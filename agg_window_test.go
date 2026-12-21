package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestAggregateFilter(t *testing.T) {
	q := func(d squill.Dialect) query {
		return squill.New(d).
			Select(
				usersActive,
				squill.CountStar().Filter(usersActive.Eq(true)),
				squill.Count(usersID).Filter(usersActive.Eq(true)),
			).
			From(users).
			GroupBy(usersActive)
	}

	check(t, "filter native pg", q(squill.Postgres),
		`SELECT "users"."active", COUNT(*) FILTER (WHERE "users"."active" = $1), COUNT("users"."id") FILTER (WHERE "users"."active" = $2) FROM "users" GROUP BY "users"."active"`,
		[]any{true, true})

	check(t, "filter native sqlite", q(squill.SQLite),
		`SELECT "users"."active", COUNT(*) FILTER (WHERE "users"."active" = ?), COUNT("users"."id") FILTER (WHERE "users"."active" = ?) FROM "users" GROUP BY "users"."active"`,
		[]any{true, true})

	check(t, "filter emulated mysql", q(squill.MySQL),
		"SELECT `users`.`active`, COUNT(CASE WHEN `users`.`active` = ? THEN 1 END), COUNT(CASE WHEN `users`.`active` = ? THEN `users`.`id` END) FROM `users` GROUP BY `users`.`active`",
		[]any{true, true})

	check(t, "filter emulated oracle", q(squill.Oracle12),
		`SELECT "users"."active", COUNT(CASE WHEN "users"."active" = :1 THEN 1 END), COUNT(CASE WHEN "users"."active" = :2 THEN "users"."id" END) FROM "users" GROUP BY "users"."active"`,
		[]any{true, true})

	// nil filter is a no-op.
	check(t, "filter nil no-op", pg.Default.Select(squill.CountStar().Filter(nil)).From(users),
		`SELECT COUNT(*) FROM "users"`, nil)
}

func TestAggregateDistinct(t *testing.T) {
	check(t, "distinct modifier", pg.Default.
		Select(squill.Count(usersID).Distinct(), squill.Sum(ordersTotal).Distinct()).
		From(users).
		InnerJoin(orders, ordersUserID.EqField(usersID)),
		`SELECT COUNT(DISTINCT "users"."id"), SUM(DISTINCT "orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id"`,
		nil)

	_, _, err := pg.Default.Select(squill.CountStar().Distinct()).From(users).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "DISTINCT is not allowed with *") {
		t.Fatalf("expected star+distinct error, got %v", err)
	}
}

func TestAggregateOrderByAndFilter(t *testing.T) {
	check(t, "aggregate order by pg", pg.Default.
		Select(squill.Sum(ordersTotal).OrderBy(squill.Asc(ordersID))).From(orders),
		`SELECT SUM("orders"."total" ORDER BY "orders"."id" ASC) FROM "orders"`, nil)

	check(t, "aggregate order by sqlite", sqlite.Default.
		Select(squill.Sum(ordersTotal).OrderBy(squill.Desc(ordersID))).From(orders),
		`SELECT SUM("orders"."total" ORDER BY "orders"."id" DESC) FROM "orders"`, nil)

	check(t, "distinct order filter combined", pg.Default.
		Select(squill.Count(ordersUserID).Distinct().
			Filter(ordersTotal.Gt(int64(10))).
			OrderBy(squill.Asc(ordersID))).From(orders),
		`SELECT COUNT(DISTINCT "orders"."user_id" ORDER BY "orders"."id" ASC) FILTER (WHERE "orders"."total" > $1) FROM "orders"`,
		[]any{int64(10)})

	checkErr(t, "aggregate order by mysql unsupported",
		mysql.Default.Select(squill.Sum(ordersTotal).OrderBy(ordersID)).From(orders),
		squill.FeatureAggOrderBy)
	checkErr(t, "aggregate order by oracle unsupported",
		oracle.Default.Select(squill.Sum(ordersTotal).OrderBy(ordersID)).From(orders),
		squill.FeatureAggOrderBy)
}

func TestWithinGroupAndPercentile(t *testing.T) {
	q := func(d squill.Dialect) query {
		return squill.New(d).
			Select(
				squill.PercentileCont(0.5, ordersTotal),
				squill.PercentileDisc(0.9, ordersTotal),
			).
			From(orders)
	}

	check(t, "percentile pg", q(squill.Postgres),
		`SELECT PERCENTILE_CONT($1) WITHIN GROUP (ORDER BY "orders"."total"), PERCENTILE_DISC($2) WITHIN GROUP (ORDER BY "orders"."total") FROM "orders"`,
		[]any{0.5, 0.9})

	check(t, "percentile oracle11", q(squill.Oracle11),
		`SELECT PERCENTILE_CONT(:1) WITHIN GROUP (ORDER BY "orders"."total"), PERCENTILE_DISC(:2) WITHIN GROUP (ORDER BY "orders"."total") FROM "orders"`,
		[]any{0.5, 0.9})

	checkErr(t, "within group mysql unsupported", q(squill.MySQL), squill.FeatureWithinGroup)
	checkErr(t, "within group sqlite unsupported", q(squill.SQLite), squill.FeatureWithinGroup)
}

func TestAggregateOverFilterEmulation(t *testing.T) {
	check(t, "mysql filter emulated with over",
		mysql.Default.Select(
			usersActive,
			squill.CountStar().Filter(usersActive.Eq(true)).Over(squill.PartitionBy(usersActive)),
		).From(users),
		"SELECT `users`.`active`, COUNT(CASE WHEN `users`.`active` = ? THEN 1 END) OVER (PARTITION BY `users`.`active`) FROM `users`",
		[]any{true})

	check(t, "pg filter native with over",
		pg.Default.Select(
			usersActive,
			squill.CountStar().Filter(usersActive.Eq(true)).Over(squill.PartitionBy(usersActive)),
		).From(users),
		`SELECT "users"."active", COUNT(*) FILTER (WHERE "users"."active" = $1) OVER (PARTITION BY "users"."active") FROM "users"`,
		[]any{true})
}

func TestWindowFunctions(t *testing.T) {
	// Generic window functions with partition, order and frames.
	check(t, "window functions pg", pg.Default.
		Select(
			ordersID,
			squill.As(squill.RowNumber().Over(squill.OrderBy(squill.Desc(ordersTotal))), "rn"),
			squill.Rank().Over(squill.PartitionBy(ordersUserID), squill.OrderBy(squill.Asc(ordersTotal))),
			squill.DenseRank().Over(squill.OrderBy(squill.Asc(ordersID))),
			squill.Lead(ordersTotal, 2).Over(squill.OrderBy(squill.Asc(ordersID))),
			squill.Lag(ordersTotal).Over(squill.OrderBy(squill.Asc(ordersID))),
			squill.FirstValue(ordersTotal).Over(squill.OrderBy(squill.Asc(ordersID))),
			squill.LastValue(ordersTotal).Over(squill.OrderBy(squill.Asc(ordersID))),
			squill.Ntile(4).Over(squill.OrderBy(squill.Asc(ordersID))),
		).
		From(orders),
		`SELECT "orders"."id", ROW_NUMBER() OVER (ORDER BY "orders"."total" DESC) AS "rn", RANK() OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."total" ASC), DENSE_RANK() OVER (ORDER BY "orders"."id" ASC), LEAD("orders"."total", 2) OVER (ORDER BY "orders"."id" ASC), LAG("orders"."total") OVER (ORDER BY "orders"."id" ASC), FIRST_VALUE("orders"."total") OVER (ORDER BY "orders"."id" ASC), LAST_VALUE("orders"."total") OVER (ORDER BY "orders"."id" ASC), NTILE(4) OVER (ORDER BY "orders"."id" ASC) FROM "orders"`,
		nil)

	// Running sum with partition + order + ROWS frame.
	running := squill.Sum(ordersTotal).Over(
		squill.PartitionBy(ordersUserID),
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
	)
	check(t, "aggregate over rows frame", pg.Default.
		Select(ordersID, running).From(orders).
		Where(ordersTotal.Gt(int64(100))),
		`SELECT "orders"."id", SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) FROM "orders" WHERE "orders"."total" > $1`,
		[]any{int64(100)})

	// RANGE and GROUPS frames.
	check(t, "range and groups frames", pg.Default.
		Select(
			squill.RowNumber().Over(squill.OrderBy(ordersID), squill.RangeBetween(squill.Preceding(1), squill.Following(1))),
			squill.Sum(ordersTotal).Over(squill.OrderBy(ordersID), squill.GroupsBetween(squill.UnboundedPreceding(), squill.UnboundedFollowing())),
		).From(orders),
		`SELECT ROW_NUMBER() OVER (ORDER BY "orders"."id" RANGE BETWEEN 1 PRECEDING AND 1 FOLLOWING), SUM("orders"."total") OVER (ORDER BY "orders"."id" GROUPS BETWEEN UNBOUNDED PRECEDING AND UNBOUNDED FOLLOWING) FROM "orders"`,
		nil)

	// Generic window function escape hatch: non-Expr args are bound.
	check(t, "generic window func", mysql.Default.
		Select(squill.WindowFunc[int64]("LAG", ordersTotal, int64(1)).Over(squill.OrderBy(squill.Asc(ordersID)))).From(orders),
		"SELECT LAG(`orders`.`total`, ?) OVER (ORDER BY `orders`.`id` ASC) FROM `orders`",
		[]any{int64(1)})

	// Oracle 11g renders window functions with :n placeholders.
	check(t, "window oracle11", oracle.V11.
		Select(squill.RowNumber().Over(squill.OrderBy(squill.Asc(usersID)))).From(users).
		Where(usersActive.Eq(true)),
		`SELECT ROW_NUMBER() OVER (ORDER BY "users"."id" ASC) FROM "users" WHERE "users"."active" = :1`,
		[]any{true})
}

func TestWindowErrors(t *testing.T) {
	// Missing Over on a window function is rejected.
	if _, _, err := pg.Default.Select(squill.RowNumber()).From(users).ToSQL(); err == nil || !strings.Contains(err.Error(), "requires Over") {
		t.Fatalf("expected requires Over error, got %v", err)
	}

	// GROUPS frame unsupported on MySQL and Oracle.
	for _, d := range []squill.Dialect{squill.MySQL, squill.Oracle12, squill.Oracle11} {
		q := squill.New(d).Select(
			squill.Sum(ordersTotal).Over(
				squill.OrderBy(ordersID),
				squill.GroupsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
			),
		).From(orders)
		checkErr(t, "groups frame "+d.Name(), q, squill.FeatureWindowFrameGroups)
	}

	// Invalid generic window function name.
	if _, _, err := pg.Default.Select(squill.WindowFunc[int64]("row_number(); DROP TABLE x").Over(squill.OrderBy(usersID))).From(users).ToSQL(); err == nil || !strings.Contains(err.Error(), "invalid function name") {
		t.Fatalf("expected invalid function name error, got %v", err)
	}
}
