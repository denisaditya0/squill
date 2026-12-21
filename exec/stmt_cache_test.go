package exec_test

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

func TestStmtCacheReuseAndHelpers(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cache := sqlexec.NewStmtCache(db)
	defer cache.Close()

	stmt := pg.Select(usersID).From(users).Where(usersID.Eq(int64(7)))
	for i := 0; i < 2; i++ {
		if _, err := sqlexec.Exec(ctx, cache, stmt); err != nil {
			t.Fatalf("Exec #%d via cache: %v", i, err)
		}
	}
	if got := rec.prepareCount(); got != 1 {
		t.Errorf("prepares after two identical Execs = %d, want 1", got)
	}

	other := pg.Select(usersID).From(users)
	if _, err := sqlexec.Exec(ctx, cache, other); err != nil {
		t.Fatalf("Exec other via cache: %v", err)
	}
	if got := rec.prepareCount(); got != 2 {
		t.Errorf("prepares after distinct SQL = %d, want 2", got)
	}

	rec.setRows([]string{"id"}, [][]driver.Value{{int64(7)}})
	var id int64
	if err := sqlexec.QueryRowScan(ctx, cache, stmt, &id); err != nil {
		t.Fatalf("QueryRowScan via cache: %v", err)
	}
	if id != 7 {
		t.Errorf("scanned id = %d, want 7", id)
	}

	type row struct {
		ID int64 `db:"id"`
	}
	rows, err := sqlexec.StructAll[row](ctx, cache, stmt)
	if err != nil {
		t.Fatalf("StructAll via cache: %v", err)
	}
	if len(rows) != 1 || rows[0].ID != 7 {
		t.Errorf("StructAll rows = %+v, want one row id=7", rows)
	}
	if got := rec.prepareCount(); got != 2 {
		t.Errorf("prepares after cached QueryRow/StructAll = %d, want 2", got)
	}
}

func TestStmtCacheCloseAndPrepareErrors(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cache := sqlexec.NewStmtCache(db)

	q := pg.Select(usersID).From(users)
	if _, err := sqlexec.Exec(ctx, cache, q); err != nil {
		t.Fatalf("Exec via cache: %v", err)
	}
	if err := cache.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := cache.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	if _, err := sqlexec.Exec(ctx, cache, q); !errors.Is(err, sqlexec.ErrStmtCacheClosed) {
		t.Errorf("Exec after Close error = %v, want ErrStmtCacheClosed", err)
	}
	var id int64
	if err := sqlexec.QueryRowScan(ctx, cache, q, &id); err == nil {
		t.Error("QueryRowScan after Close should return an error")
	}

	// Prepare failure: Exec surfaces it directly; QueryRowScan delegates to the
	// source so Scan reports the prepare error.
	rec.setFailPrepareOn("orders")
	cache2 := sqlexec.NewStmtCache(db)
	defer cache2.Close()
	bad := pg.Select(usersID).From("orders")
	if _, err := sqlexec.Exec(ctx, cache2, bad); err == nil || !strings.Contains(err.Error(), "fake prepare failure") {
		t.Errorf("Exec prepare failure = %v", err)
	}
	if err := sqlexec.QueryRowScan(ctx, cache2, bad, &id); err == nil || !strings.Contains(err.Error(), "fake prepare failure") {
		t.Errorf("QueryRowScan prepare failure = %v", err)
	}
}
