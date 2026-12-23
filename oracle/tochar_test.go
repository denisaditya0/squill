package oracle_test

import (
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/oracle"
)

func TestToChar(t *testing.T) {
	tbl := squill.T("events")
	createdAt := squill.NewField[time.Time](tbl, "created_at")

	sql, args, err := oracle.Default.Select(oracle.ToChar(createdAt, "YYYY-MM-DD")).From(tbl).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT TO_CHAR("events"."created_at", 'YYYY-MM-DD') FROM "events"`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 0 {
		t.Errorf("args = %#v, want none", args)
	}
}

func TestToCharRejectsUnsafeFormat(t *testing.T) {
	tbl := squill.T("events")
	createdAt := squill.NewField[time.Time](tbl, "created_at")
	for _, bad := range []string{"", "YYYY-MM-DD'", "YYYY' OR 1=1 --", "YYYY\nMM", `YYYY"MM`} {
		t.Run(bad, func(t *testing.T) {
			_, _, err := oracle.Default.Select(oracle.ToChar(createdAt, bad)).From(tbl).ToSQL()
			if err == nil {
				t.Fatalf("format %q rendered; want an error", bad)
			}
			if !strings.Contains(err.Error(), "oracle.ToChar") {
				t.Errorf("error = %v, want it to name oracle.ToChar", err)
			}
		})
	}
}
