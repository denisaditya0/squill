package squill_test

import (
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// TestComparisonExprVariants covers the *Expr comparison helpers, so a column
// can be compared against a function/column without dropping to squill.Op:
//
//	updatedAt.LtExpr(pg.Now())   instead of   squill.Op(updatedAt, "<", pg.Now())
func TestComparisonExprVariants(t *testing.T) {
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
	createdAt := squill.NewUnqualifiedField[time.Time]("created_at")
	retry := squill.NewUnqualifiedField[int32]("retry")

	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "lte against a function",
			stmt: pg.Default.Select(updatedAt).From(users).Where(updatedAt.LteExpr(pg.Now())),
			want: `SELECT "updated_at" FROM "users" WHERE "updated_at" <= now()`,
		},
		{
			name: "lt against a column",
			stmt: pg.Default.Select(createdAt).From(users).Where(createdAt.LtExpr(updatedAt)),
			want: `SELECT "created_at" FROM "users" WHERE "created_at" < "updated_at"`,
		},
		{
			name: "gt and gte",
			stmt: pg.Default.Update(users).Set("status", "x").
				Where(updatedAt.GtExpr(createdAt), retry.GteExpr(squill.Raw("1"))),
			want: `UPDATE "users" SET "status" = $1 WHERE "updated_at" > "created_at" AND "retry" >= 1`,
		},
		{
			name: "ne against an expression",
			stmt: pg.Default.Select(createdAt).From(users).Where(createdAt.NeExpr(updatedAt)),
			want: `SELECT "created_at" FROM "users" WHERE "created_at" <> "updated_at"`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := tc.stmt.ToSQL()
			if err != nil {
				t.Fatalf("ToSQL: %v", err)
			}
			if got != tc.want {
				t.Errorf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}
