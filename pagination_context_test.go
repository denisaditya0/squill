package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// A paginated subquery used to build a fresh ctx that dropped unqualified,
// upsertTarget and shared. Existing(...) inside such a subquery lost the upsert
// target qualifier, and a Param shared with the outer statement was bound twice.
func TestPaginationPreservesRenderState(t *testing.T) {
	inner := pg.Default.Select(ordersID).From(orders).
		Where(squill.Existing[bool]("active").Eq(true)).Limit(1)
	stmt := pg.Default.InsertInto(users).Columns("email").Values("a@x").
		OnConflict("email").DoUpdate("name").
		Where(squill.Exists(inner))
	sql, args, err := stmt.ToSQL()
	if err != nil {
		t.Fatalf("upsert exists paginated: %v", err)
	}
	if !strings.Contains(sql, `"users"."active" = $2`) {
		t.Errorf("Existing inside paginated subquery lost its qualifier: %s", sql)
	}
	if len(args) != 2 || args[0] != "a@x" || args[1] != true {
		t.Errorf("args = %#v, want [a@x true]", args)
	}

	p := squill.Param(int64(5))
	sub := pg.Default.Select(ordersUserID).From(orders).
		Where(ordersTotal.LtExpr(p)).Limit(1)
	outer := pg.Default.Select(usersID).From(users).
		Where(usersID.GtExpr(p), usersID.InQuery(sub))
	sql, args, err = outer.ToSQL()
	if err != nil {
		t.Fatalf("shared param paginated: %v", err)
	}
	if strings.Count(sql, "$1") != 2 || len(args) != 1 || args[0] != int64(5) {
		t.Errorf("Param not shared across paginated subquery: %s args %#v", sql, args)
	}
}
