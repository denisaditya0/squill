package pg_test

import (
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// TestAgo pins the reclaim-window predicate: a column compared with "n minutes
// ago" and no raw SQL.
func TestAgo(t *testing.T) {
	users := squill.T("katalon_execution_epc")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")

	sql, args, err := pg.Default.Update(users).
		Set("callback_status", "INITIATED").
		Where(updatedAt.LtExpr(pg.Ago(35, squill.IntervalMinute))).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `UPDATE "katalon_execution_epc" SET "callback_status" = $1 WHERE "updated_at" < (now() - INTERVAL '35' MINUTE)`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 1 {
		t.Errorf("args = %v, want only the SET value (the window count is inlined)", args)
	}
}

// TestAgoRejectsUnknownUnit keeps the unit closed: an unknown unit fails at
// render instead of emitting invalid SQL.
func TestAgoRejectsUnknownUnit(t *testing.T) {
	users := squill.T("t")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
	stmt := pg.Default.Select(updatedAt).From(users).
		Where(updatedAt.LtExpr(pg.Ago(5, squill.IntervalUnit("FORTNIGHT"))))
	if _, _, err := stmt.ToSQL(); err == nil {
		t.Fatal("unknown interval unit rendered; want an error")
	}
}
