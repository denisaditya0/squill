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

func TestNamedWindows(t *testing.T) {
	w := squill.Window("w", squill.PartitionBy(usersActive), squill.OrderBy(squill.Desc(usersID)))
	w2 := squill.Window("w2", squill.PartitionBy(usersActive))

	check(t, "named window pg", pg.Default.
		Select(usersID, squill.RowNumber().OverNamed("w")).From(users).Window(w),
		`SELECT "users"."id", ROW_NUMBER() OVER "w" FROM "users" WINDOW "w" AS (PARTITION BY "users"."active" ORDER BY "users"."id" DESC)`, nil)

	check(t, "named window mysql", mysql.Default.
		Select(usersID, squill.RowNumber().OverNamed("w")).From(users).Window(w),
		"SELECT `users`.`id`, ROW_NUMBER() OVER `w` FROM `users` WINDOW `w` AS (PARTITION BY `users`.`active` ORDER BY `users`.`id` DESC)", nil)

	check(t, "named window sqlite", sqlite.Default.
		Select(usersID, squill.RowNumber().OverNamed("w")).From(users).Window(w),
		`SELECT "users"."id", ROW_NUMBER() OVER "w" FROM "users" WINDOW "w" AS (PARTITION BY "users"."active" ORDER BY "users"."id" DESC)`, nil)

	check(t, "named window oracle12", oracle.Default.
		Select(usersID, squill.RowNumber().OverNamed("w")).From(users).Window(w),
		`SELECT "users"."id", ROW_NUMBER() OVER "w" FROM "users" WINDOW "w" AS (PARTITION BY "users"."active" ORDER BY "users"."id" DESC)`, nil)

	checkErr(t, "named window oracle11", oracle.V11.
		Select(usersID, squill.RowNumber().OverNamed("w")).From(users).Window(w), squill.FeatureNamedWindow)

	// Several definitions, an aggregate reference, and WINDOW placed before
	// ORDER BY.
	check(t, "multiple named windows", pg.Default.
		Select(usersID, squill.RowNumber().OverNamed("w"), squill.Sum(ordersTotal).OverNamed("w2")).
		From(users).
		InnerJoin(orders, ordersUserID.EqField(usersID)).
		Window(w, w2).
		OrderBy(squill.Asc(usersID)),
		`SELECT "users"."id", ROW_NUMBER() OVER "w", SUM("orders"."total") OVER "w2" FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" WINDOW "w" AS (PARTITION BY "users"."active" ORDER BY "users"."id" DESC), "w2" AS (PARTITION BY "users"."active") ORDER BY "users"."id" ASC`, nil)

	expectErrContains(t, "named ref with definition", pg.Default.
		Select(squill.RowNumber().OverNamed("w").Over(squill.PartitionBy(usersID))).From(users),
		"cannot carry its own definition")
	expectErrContains(t, "empty window name", pg.Default.
		Select(squill.RowNumber().OverNamed("w")).From(users).Window(squill.Window("")),
		"requires a non-empty name")
}

func TestWindowFrameExclude(t *testing.T) {
	sum := func(d squill.Dialect, ex squill.WindowOption) query {
		return squill.New(d).Select(squill.Sum(ordersTotal).Over(
			squill.OrderBy(squill.Asc(ordersID)),
			squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
			ex,
		)).From(orders)
	}

	check(t, "exclude current row pg", sum(squill.Postgres, squill.ExcludeCurrentRow()),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE CURRENT ROW) FROM "orders"`, nil)
	check(t, "exclude group pg", sum(squill.Postgres, squill.ExcludeGroup()),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE GROUP) FROM "orders"`, nil)
	check(t, "exclude ties sqlite", sum(squill.SQLite, squill.ExcludeTies()),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE TIES) FROM "orders"`, nil)
	check(t, "exclude no others pg", sum(squill.Postgres, squill.ExcludeNoOthers()),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW EXCLUDE NO OTHERS) FROM "orders"`, nil)

	for _, d := range []squill.Dialect{squill.MySQL, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "exclude "+d.Name(), sum(d, squill.ExcludeCurrentRow()), squill.FeatureWindowFrameExclude)
	}

	expectErrContains(t, "exclude without frame", pg.Default.
		Select(squill.Sum(ordersTotal).Over(squill.OrderBy(ordersID), squill.ExcludeCurrentRow())).From(orders),
		"EXCLUDE requires a frame clause")
}

func TestWindowIgnoreNulls(t *testing.T) {
	check(t, "ignore nulls oracle12", oracle.Default.
		Select(squill.FirstValue(ordersTotal).IgnoreNulls().Over(squill.OrderBy(squill.Asc(ordersID)))).From(orders),
		`SELECT FIRST_VALUE("orders"."total" IGNORE NULLS) OVER (ORDER BY "orders"."id" ASC) FROM "orders"`, nil)

	check(t, "respect nulls oracle11", oracle.V11.
		Select(squill.LastValue(ordersTotal).RespectNulls().Over(squill.OrderBy(squill.Asc(ordersID)))).From(orders),
		`SELECT LAST_VALUE("orders"."total" RESPECT NULLS) OVER (ORDER BY "orders"."id" ASC) FROM "orders"`, nil)

	for _, d := range []squill.Dialect{squill.Postgres, squill.MySQL, squill.SQLite} {
		checkErr(t, "ignore nulls "+d.Name(), squill.New(d).
			Select(squill.FirstValue(ordersTotal).IgnoreNulls().Over(squill.OrderBy(ordersID))).From(orders),
			squill.FeatureIgnoreNulls)
	}
}

func TestWindowRangeInterval(t *testing.T) {
	check(t, "range interval pg", pg.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC RANGE BETWEEN INTERVAL '1' DAY PRECEDING AND CURRENT ROW) FROM "orders"`, nil)

	check(t, "range interval following pg", pg.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.UnboundedPreceding(), squill.FollowingInterval(2, squill.IntervalHour)),
	)).From(orders),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC RANGE BETWEEN UNBOUNDED PRECEDING AND INTERVAL '2' HOUR FOLLOWING) FROM "orders"`, nil)

	check(t, "range interval mysql", mysql.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders),
		"SELECT SUM(`orders`.`total`) OVER (ORDER BY `orders`.`id` ASC RANGE BETWEEN INTERVAL 1 DAY PRECEDING AND CURRENT ROW) FROM `orders`", nil)

	check(t, "range interval oracle", oracle.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders),
		`SELECT SUM("orders"."total") OVER (ORDER BY "orders"."id" ASC RANGE BETWEEN INTERVAL '1' DAY PRECEDING AND CURRENT ROW) FROM "orders"`, nil)

	checkErr(t, "range interval sqlite", sqlite.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders), squill.FeatureWindowRangeInterval)

	expectErrContains(t, "invalid interval unit", pg.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalUnit("FORTNIGHT")), squill.CurrentRow()),
	)).From(orders), "is not one of")

	expectErrContains(t, "interval bound with rows frame", pg.Default.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RowsBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders), "INTERVAL frame bounds require RangeBetween")
}

func TestCuratedRankAndAggregates(t *testing.T) {
	check(t, "rank family pg", pg.Default.Select(
		squill.CumeDist().Over(squill.OrderBy(squill.Asc(ordersID))),
		squill.PercentRank().Over(squill.OrderBy(squill.Asc(ordersID))),
		squill.NthValue(ordersTotal, 2).Over(squill.OrderBy(squill.Asc(ordersID))),
	).From(orders),
		`SELECT CUME_DIST() OVER (ORDER BY "orders"."id" ASC), PERCENT_RANK() OVER (ORDER BY "orders"."id" ASC), NTH_VALUE("orders"."total", 2) OVER (ORDER BY "orders"."id" ASC) FROM "orders"`, nil)

	check(t, "array agg pg", pg.Default.Select(squill.ArrayAgg(ordersTotal)).From(orders),
		`SELECT ARRAY_AGG("orders"."total") FROM "orders"`, nil)
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "array agg "+d.Name(), squill.New(d).
			Select(squill.ArrayAgg(ordersTotal)).From(orders), squill.FeatureArrayAgg)
	}

	check(t, "json agg pg", pg.Default.Select(squill.JSONAgg(ordersTotal)).From(orders),
		`SELECT JSON_AGG("orders"."total") FROM "orders"`, nil)
	check(t, "json agg mysql", mysql.Default.Select(squill.JSONAgg(ordersTotal)).From(orders),
		"SELECT JSON_ARRAYAGG(`orders`.`total`) FROM `orders`", nil)
	check(t, "json agg sqlite", sqlite.Default.Select(squill.JSONAgg(ordersTotal)).From(orders),
		`SELECT json_group_array("orders"."total") FROM "orders"`, nil)
	check(t, "json agg oracle12", oracle.Default.Select(squill.JSONAgg(ordersTotal)).From(orders),
		`SELECT JSON_ARRAYAGG("orders"."total") FROM "orders"`, nil)
	checkErr(t, "json agg oracle11", oracle.V11.
		Select(squill.JSONAgg(ordersTotal)).From(orders), squill.FeatureJSONAgg)

	check(t, "bool agg pg", pg.Default.Select(squill.BoolAnd(usersActive), squill.BoolOr(usersActive)).From(users),
		`SELECT BOOL_AND("users"."active"), BOOL_OR("users"."active") FROM "users"`, nil)
	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle12, squill.Oracle11} {
		checkErr(t, "bool agg "+d.Name(), squill.New(d).
			Select(squill.BoolAnd(usersActive)).From(users), squill.FeatureBoolAgg)
	}

	check(t, "grouping pg", pg.Default.
		Select(usersActive, squill.Grouping(usersActive)).From(users).
		GroupBy(usersActive).Rollup(usersID),
		`SELECT "users"."active", GROUPING("users"."active") FROM "users" GROUP BY "users"."active", ROLLUP ("users"."id")`, nil)
	check(t, "grouping mysql", mysql.Default.
		Select(usersActive, squill.Grouping(usersActive)).From(users).
		GroupBy(usersActive).Rollup(usersID),
		"SELECT `users`.`active`, GROUPING(`users`.`active`) FROM `users` GROUP BY `users`.`active`, ROLLUP (`users`.`id`)", nil)
	checkErr(t, "grouping sqlite", sqlite.Default.
		Select(usersActive, squill.Grouping(usersActive)).From(users).
		GroupBy(usersActive).Rollup(usersID), squill.FeatureGrouping)
}
