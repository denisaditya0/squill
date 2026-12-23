package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func TestAsOutputProjectionMatchesAs(t *testing.T) {
	for _, f := range factories() {
		total := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "total")
		if total.Alias() != "total" || total.Name() != "total" {
			t.Errorf("%s: Alias/Name = %q/%q", f.name, total.Alias(), total.Name())
		}
		typed := f.db.Select(ordersUserID, total.Projection()).From(orders).GroupBy(ordersUserID)
		plain := f.db.Select(ordersUserID, squill.As(squill.Sum(ordersTotal).Value, "total")).
			From(orders).GroupBy(ordersUserID)
		renderSame(t, f.name+" projection", typed, plain)
	}
}

func TestAsOutputReferenceInOrderAndOuterWhere(t *testing.T) {
	total := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "total")

	// Same-SELECT ORDER BY through the typed reference.
	inner := pg.Default.Select(ordersUserID, total.Projection()).From(orders).
		GroupBy(ordersUserID).OrderBy(squill.Desc(total))
	check(t, "same select order by", inner,
		`SELECT "orders"."user_id", SUM("orders"."total") AS "total" FROM "orders" GROUP BY "orders"."user_id" ORDER BY "total" DESC`,
		nil)

	// Outer query over a derived table: Where/OrderBy through the same handle,
	// replacing NewUnqualifiedField[any]("total").
	d := squill.SubqueryAs(
		pg.Default.Select(ordersUserID, total.Projection()).From(orders).GroupBy(ordersUserID),
		"d")
	outer := pg.Default.Select(d.Field[int64]("user_id")).From(d).
		Where(total.Gt(int64(10))).OrderBy(squill.Desc(total))
	check(t, "outer where and order",
		outer,
		`SELECT "d"."user_id" FROM (SELECT "orders"."user_id", SUM("orders"."total") AS "total" FROM "orders" GROUP BY "orders"."user_id") AS "d" WHERE "total" > $1 ORDER BY "total" DESC`,
		[]any{int64(10)})
}

func TestAsOutputQuotingPerDialect(t *testing.T) {
	total := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "total")
	for _, f := range factories() {
		q := f.db.Select(usersID).From(users).Where(total.Gt(int64(1)))
		sql, args := renderSQL(t, f.name, q)
		want := `"total" > `
		if f.name == "mysql" {
			want = "`total` > "
		}
		if !strings.Contains(sql, want) || len(args) != 1 || args[0] != int64(1) {
			t.Errorf("%s: output ref = %q args %#v, want %q", f.name, sql, args, want)
		}
	}
}

func TestAsOutputReferenceIsNeverExpression(t *testing.T) {
	total := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "total")
	// Selecting the handle itself emits the identifier reference, not the
	// expression; the aliased expression comes from Projection().
	check(t, "select handle is identifier",
		pg.Default.Select(total).From(orders),
		`SELECT "total" FROM "orders"`, nil)
	// A derived table built over a select of the handle still names the output.
	d := squill.SubqueryAs(pg.Default.Select(total), "d")
	expectErrContains(t, "derived names output ref",
		pg.Default.Select(d.Field[int64]("missing")).From(d), "available: total")
}

func TestAsOutputZeroAndEmptyAliasFailClosed(t *testing.T) {
	bad := squill.AsOutput[int64](squill.Sum(ordersTotal).Value, "")
	expectErrContains(t, "empty alias projection", pg.Default.Select(bad.Projection()), "non-empty alias")
	expectErrContains(t, "empty alias reference", pg.Default.Select(ordersUserID).From(orders).Where(bad.Gt(int64(1))), "non-empty alias")

	var zero squill.Output[int64]
	expectErrContains(t, "zero projection", pg.Default.Select(zero.Projection()), "AsOutput")
	expectErrContains(t, "zero reference", pg.Default.Select(ordersUserID).From(orders).Where(zero.Gt(int64(1))), "nil Value")
}
