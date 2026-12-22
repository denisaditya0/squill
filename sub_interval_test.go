package squill_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

// TestSubInterval covers interval arithmetic with an explicit anchor, which is
// what a reclaim window needs: now() is the transaction start on PostgreSQL, so
// clock_timestamp() is often the right anchor.
func TestSubInterval(t *testing.T) {
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")

	cases := []struct {
		name    string
		stmt    squill.Statement
		want    string
		wantErr string
	}{
		{
			name: "postgres clock_timestamp anchor",
			stmt: pg.Default.Select(updatedAt).From(users).
				Where(updatedAt.LtExpr(squill.SubInterval(pg.ClockTimestamp(), 35, squill.IntervalMinute))),
			want: `SELECT "updated_at" FROM "users" WHERE "updated_at" < (clock_timestamp() - INTERVAL '35' MINUTE)`,
		},
		{
			name: "postgres statement_timestamp anchor",
			stmt: pg.Default.Select(updatedAt).From(users).
				Where(updatedAt.LtExpr(squill.SubInterval(pg.StatementTimestamp(), 2, squill.IntervalHour))),
			want: `SELECT "updated_at" FROM "users" WHERE "updated_at" < (statement_timestamp() - INTERVAL '2' HOUR)`,
		},
		{
			name: "oracle anchor",
			stmt: oracle.Default.Select(updatedAt).From(squill.T("t")).
				Where(updatedAt.LtExpr(squill.SubInterval(oracle.Now(), 30, squill.IntervalMinute))),
			want: `SELECT "updated_at" FROM "t" WHERE "updated_at" < (SYSTIMESTAMP - INTERVAL '30' MINUTE)`,
		},
		{
			name: "mysql infix interval",
			stmt: mysql.Default.Select(updatedAt).From(squill.T("t")).
				Where(updatedAt.LtExpr(squill.SubInterval(mysql.Now(), 35, squill.IntervalMinute))),
			want: "SELECT `updated_at` FROM `t` WHERE `updated_at` < (NOW() - INTERVAL 35 MINUTE)",
		},
		{
			name: "sqlite has no interval syntax",
			stmt: sqlite.Default.Select(updatedAt).From(squill.T("t")).
				Where(updatedAt.LtExpr(squill.SubInterval(sqlite.Now(), 35, squill.IntervalMinute))),
			wantErr: "INTERVAL",
		},
		{
			name: "unknown unit fails closed",
			stmt: pg.Default.Select(updatedAt).From(users).
				Where(updatedAt.LtExpr(squill.SubInterval(pg.Now(), 5, squill.IntervalUnit("FORTNIGHT")))),
			wantErr: "FORTNIGHT",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, args, err := tc.stmt.ToSQL()
			if tc.wantErr != "" {
				if err == nil {
					t.Fatalf("want error containing %q, got SQL:\n  %s", tc.wantErr, got)
				}
				if !strings.Contains(err.Error(), tc.wantErr) {
					t.Errorf("err = %v, want it to mention %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("ToSQL: %v", err)
			}
			if got != tc.want {
				t.Errorf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
			if !reflect.DeepEqual(args, []any(nil)) {
				t.Errorf("args = %v, want none (the count is inlined)", args)
			}
		})
	}
}
