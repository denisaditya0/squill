package pg_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// TestWasInserted covers the upsert split: RETURNING (xmax = 0) AS is_insert, so
// one statement reports whether the row was inserted or updated.
func TestWasInserted(t *testing.T) {
	tbl := squill.T("settings")
	sql, args, err := pg.Default.InsertInto(tbl).Columns("k", "v").
		Values("a", "b").
		OnConflict("k").DoUpdate("v").
		Returning("k", squill.As(pg.WasInserted(), "is_insert")).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `INSERT INTO "settings" ("k", "v") VALUES ($1, $2) ON CONFLICT ("k") DO UPDATE SET "v" = EXCLUDED."v" RETURNING k, (xmax = 0) AS "is_insert"`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 2 {
		t.Errorf("args = %v, want 2 (xmax is a system column, not a bind)", args)
	}
}
