package squill_test

import (
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

// TestUnqualifiedField covers NewUnqualifiedField: a typed column that renders
// without its table qualifier, for single-table statements where the qualifier
// is noise or trips a SQL-text consumer.
func TestUnqualifiedField(t *testing.T) {
	status := squill.NewUnqualifiedField[string]("status")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")

	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "update where stays unqualified",
			stmt: pg.Default.Update(users).Set("status", "picked").
				Where(status.Eq("ready"),
					squill.Op(updatedAt, "<", squill.Op(pg.Now(), "-", squill.IntervalValue(35, squill.IntervalMinute)))),
			want: `UPDATE "users" SET "status" = $1 WHERE "status" = $2 AND ("updated_at" < (now() - INTERVAL '35' MINUTE))`,
		},
		{
			name: "select keeps quoting per dialect",
			stmt: mysql.Default.Select(updatedAt).From(users).Where(status.Eq("ready")),
			want: "SELECT `updated_at` FROM `users` WHERE `status` = ?",
		},
		{
			name: "reserved word still quoted",
			stmt: pg.Default.Select(squill.NewUnqualifiedField[string]("order")).From(users),
			want: `SELECT "order" FROM "users"`,
		},
		{
			name: "in list and null check stay typed",
			stmt: pg.Default.DeleteFrom(users).Where(status.In("a", "b"), status.IsNull()),
			want: `DELETE FROM "users" WHERE "status" IN ($1, $2) AND "status" IS NULL`,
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

// TestUnqualifiedFieldIsAmbiguousInJoins documents the trade: the builder does
// not reject an unqualified column in a multi-table statement, so the server is
// what catches it. The test pins that rendering (so a later change to
// auto-qualify would be a deliberate decision, not a silent one).
func TestUnqualifiedFieldIsAmbiguousInJoins(t *testing.T) {
	id := squill.NewUnqualifiedField[int64]("id")
	got, _, err := pg.Default.Select(id).From(users).
		InnerJoin(orders, ordersUserID.EqField(usersID)).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT "id" FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id"`
	if got != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", got, want)
	}
}
