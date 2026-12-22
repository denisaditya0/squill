package exec_test

import (
	"context"
	"database/sql/driver"
	"testing"

	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

type scanRow struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func scanRows(n int) (cols []string, rows [][]driver.Value) {
	cols = []string{"id", "name"}
	rows = make([][]driver.Value, n)
	for i := range rows {
		rows[i] = []driver.Value{int64(i + 1), "user-" + string(rune('a'+i%26))}
	}
	return cols, rows
}

func TestStructAllScansEveryRow(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cols, data := scanRows(100)
	rec.setRows(cols, data)

	got, err := sqlexec.StructAll[scanRow](ctx, db, pg.Select(usersID, usersName).From(users))
	if err != nil {
		t.Fatalf("StructAll: %v", err)
	}
	if len(got) != len(data) {
		t.Fatalf("rows = %d, want %d", len(got), len(data))
	}
	for i, want := range data {
		if got[i].ID != want[0].(int64) || got[i].Name != want[1].(string) {
			t.Fatalf("row %d = %+v, want id=%v name=%v", i, got[i], want[0], want[1])
		}
	}

	// Columns the result set does not cover must stay zero, not carry over from
	// the previous row.
	type narrow struct {
		ID   int64  `db:"id"`
		Name string `db:"name"`
		Note string `db:"note"`
	}
	rec.setRows([]string{"id"}, [][]driver.Value{{int64(1)}, {int64(2)}})
	narrowRows, err := sqlexec.StructAll[narrow](ctx, db, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("StructAll narrow: %v", err)
	}
	for i, r := range narrowRows {
		if r.ID != int64(i+1) || r.Name != "" || r.Note != "" {
			t.Fatalf("narrow row %d = %+v", i, r)
		}
	}
}

type ScanInner struct {
	City string `db:"city"`
}

type ScanOuter struct {
	*ScanInner
	ID int64 `db:"id"`
}

func TestStructAllRebindsEmbeddedPointerPerRow(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"id", "city"}, [][]driver.Value{
		{int64(1), "berlin"},
		{int64(2), "lisbon"},
	})

	got, err := sqlexec.StructAll[ScanOuter](ctx, db, pg.Select(usersID, usersName).From(users))
	if err != nil {
		t.Fatalf("StructAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("rows = %d, want 2", len(got))
	}
	// Each row must own its embedded struct; sharing one would make both rows
	// point at the last city.
	if got[0].ScanInner == nil || got[1].ScanInner == nil {
		t.Fatalf("embedded pointer not allocated: %+v", got)
	}
	if got[0].City != "berlin" || got[1].City != "lisbon" {
		t.Fatalf("cities = %q, %q; want berlin, lisbon", got[0].City, got[1].City)
	}
	if got[0].ScanInner == got[1].ScanInner {
		t.Fatal("rows share one embedded struct")
	}
}

// TestStructAllFewerAllocsThanPerRowScan pins the reason StructAll exists: it
// resolves the column mapping and destination slice once per result set instead
// of once per row.
func TestStructAllFewerAllocsThanPerRowScan(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cols, data := scanRows(20)
	rec.setRows(cols, data)
	stmt := pg.Select(usersID, usersName).From(users)

	fast := testing.AllocsPerRun(20, func() {
		if _, err := sqlexec.StructAll[scanRow](ctx, db, stmt); err != nil {
			t.Fatalf("StructAll: %v", err)
		}
	})
	perRow := testing.AllocsPerRun(20, func() {
		if _, err := sqlexec.All[scanRow](ctx, db, stmt, sqlexec.StructScan[scanRow]); err != nil {
			t.Fatalf("All: %v", err)
		}
	})
	t.Logf("allocs per %d-row result set: StructAll=%.0f per-row=%.0f", len(data), fast, perRow)
	if fast >= perRow {
		t.Errorf("StructAll allocs = %.0f, want fewer than per-row %.0f", fast, perRow)
	}
}

func BenchmarkStructAll(b *testing.B) {
	ctx := context.Background()
	db, rec := openFake(b)
	cols, data := scanRows(100)
	rec.setRows(cols, data)
	stmt := pg.Select(usersID, usersName).From(users)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sqlexec.StructAll[scanRow](ctx, db, stmt); err != nil {
			b.Fatalf("StructAll: %v", err)
		}
	}
}

func BenchmarkStructScanPerRow(b *testing.B) {
	ctx := context.Background()
	db, rec := openFake(b)
	cols, data := scanRows(100)
	rec.setRows(cols, data)
	stmt := pg.Select(usersID, usersName).From(users)

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := sqlexec.All[scanRow](ctx, db, stmt, sqlexec.StructScan[scanRow]); err != nil {
			b.Fatalf("All: %v", err)
		}
	}
}
