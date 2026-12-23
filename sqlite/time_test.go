package sqlite_test

import (
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/sqlite"
)

// TestAgo covers the shape SQLite forces: datetime('now', '-35 minutes'). The
// modifier is a literal because SQLite has no interval type, so the test pins
// both the word and the sign.
func TestAgo(t *testing.T) {
	tbl := squill.T("jobs")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "subquery predicate",
			stmt: sqlite.Default.Select(squill.NewUnqualifiedField[int64]("id")).From(tbl).
				Where(updatedAt.LtExpr(sqlite.Ago(35, squill.IntervalMinute))),
			want: `SELECT "id" FROM "jobs" WHERE "updated_at" < datetime('now', '-35 minutes')`,
		},
		{
			name: "day window",
			stmt: sqlite.Default.Select(squill.NewUnqualifiedField[int64]("id")).From(tbl).
				Where(updatedAt.LtExpr(sqlite.Ago(3, squill.IntervalDay))),
			want: `SELECT "id" FROM "jobs" WHERE "updated_at" < datetime('now', '-3 days')`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, args, err := tc.stmt.ToSQL()
			if err != nil {
				t.Fatalf("ToSQL: %v", err)
			}
			if got != tc.want {
				t.Errorf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
			if len(args) != 0 {
				t.Errorf("args = %v, want none (the modifier is inlined)", args)
			}
		})
	}
}

// TestAgoRejectsUnknownUnit: an unrecognised modifier is silently a no-op in
// SQLite, so the helper must fail at render instead of emitting one.
func TestAgoRejectsUnknownUnit(t *testing.T) {
	tbl := squill.T("t")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
	stmt := sqlite.Default.Select(updatedAt).From(tbl).
		Where(updatedAt.LtExpr(sqlite.Ago(5, squill.IntervalUnit("FORTNIGHT"))))
	_, _, err := stmt.ToSQL()
	if err == nil {
		t.Fatal("unknown unit rendered; want an error")
	}
	if !strings.Contains(err.Error(), "FORTNIGHT") {
		t.Errorf("err = %v, want it to name the unit", err)
	}
}
