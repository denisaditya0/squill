package mysql_test

import (
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
)

// TestAgo pins MySQL's spelling: no quotes, no bind, the count inlined exactly
// as jOOQ renders it.
func TestAgo(t *testing.T) {
	tbl := squill.T("t")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")

	sql, args, err := mysql.Default.Update(tbl).
		Set("status", "X").
		Where(updatedAt.LtExpr(mysql.Ago(35, squill.IntervalMinute))).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = "UPDATE `t` SET `status` = ? WHERE `updated_at` < (NOW() - INTERVAL 35 MINUTE)"
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 1 {
		t.Errorf("args = %v, want only the SET value", args)
	}
}

// TestAgoFailsClosed: MySQL cannot represent an interval as a value expression,
// so an unknown unit must produce an error rather than invalid SQL.
func TestAgoFailsClosed(t *testing.T) {
	tbl := squill.T("t")
	updatedAt := squill.NewUnqualifiedField[time.Time]("updated_at")
	stmt := mysql.Default.Select(updatedAt).From(tbl).
		Where(updatedAt.LtExpr(mysql.Ago(5, squill.IntervalUnit("FORTNIGHT"))))
	if _, _, err := stmt.ToSQL(); err == nil {
		t.Fatal("unknown interval unit rendered; want an error")
	}
}
