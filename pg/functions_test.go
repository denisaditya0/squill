package pg_test

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func TestToChar(t *testing.T) {
	tbl := squill.T("events")
	createdAt := squill.NewField[time.Time](tbl, "created_at")

	sql, args, err := pg.Default.Select(pg.ToChar(createdAt, "YYYY-MM-DD")).From(tbl).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT to_char("events"."created_at", $1) FROM "events"`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if !reflect.DeepEqual(args, []any{"YYYY-MM-DD"}) {
		t.Errorf("args = %#v, want the bound format", args)
	}
}

func TestJSONBArrayElementsText(t *testing.T) {
	tbl := squill.T("events")
	payload := squill.NewField[string](tbl, "payload")

	sql, args, err := pg.Default.Select(pg.JSONBArrayElementsText(payload)).From(tbl).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT jsonb_array_elements_text("events"."payload") FROM "events"`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 0 {
		t.Errorf("args = %#v, want none", args)
	}
}

func TestConcat(t *testing.T) {
	tbl := squill.T("events")
	sql, args, err := pg.Default.Select(pg.Concat("a", squill.Raw("NULL"), "b")).From(tbl).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT concat($1, NULL, $2) FROM "events"`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if !reflect.DeepEqual(args, []any{"a", "b"}) {
		t.Errorf("args = %#v, want a and b bound", args)
	}

	if _, _, err := pg.Default.Select(pg.Concat()).ToSQL(); err == nil || !strings.Contains(err.Error(), "at least one value") {
		t.Errorf("empty Concat error = %v, want at-least-one-value error", err)
	}
}

func TestGenRandomUUID(t *testing.T) {
	sql, args, err := pg.Default.Select(pg.GenRandomUUID()).ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `SELECT CAST(gen_random_uuid() AS text)`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 0 {
		t.Errorf("args = %#v, want none", args)
	}
}
