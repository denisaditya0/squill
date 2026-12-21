package exec_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

func TestAllFetchQueryRowScan(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"n"}, [][]driver.Value{{int64(1)}, {int64(2)}, {int64(3)}})

	got, err := sqlexec.All(ctx, db, pg.Select(usersID).From(users), func(rows *sql.Rows) (int64, error) {
		var n int64
		err := rows.Scan(&n)
		return n, err
	})
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	if len(got) != 3 || got[0] != 1 || got[1] != 2 || got[2] != 3 {
		t.Fatalf("All = %v, want [1 2 3]", got)
	}

	count := 0
	err = sqlexec.Fetch(ctx, db, pg.Select(usersID).From(users), func(rows *sql.Rows) error {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return err
		}
		count++
		return nil
	})
	if err != nil || count != 3 {
		t.Fatalf("Fetch count=%d err=%v; want 3, nil", count, err)
	}

	rec.setRows([]string{"n"}, [][]driver.Value{{int64(7)}})
	var n int64
	if err := sqlexec.QueryRowScan(ctx, db, pg.Select(usersID).From(users), &n); err != nil {
		t.Fatalf("QueryRowScan: %v", err)
	}
	if n != 7 {
		t.Fatalf("QueryRowScan n = %d, want 7", n)
	}

	rec.setRows(nil, nil)
	if err := sqlexec.QueryRowScan(ctx, db, pg.Select(usersID).From(users), &n); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("QueryRowScan no rows = %v, want sql.ErrNoRows", err)
	}
}

func TestAllScanErrorStops(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"n"}, [][]driver.Value{{int64(1)}, {int64(2)}, {int64(3)}})
	sentinel := errors.New("scan stop")
	got, err := sqlexec.All(ctx, db, pg.Select(usersID).From(users), func(rows *sql.Rows) (int64, error) {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return 0, err
		}
		if n == 2 {
			return 0, sentinel
		}
		return n, nil
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("All err = %v, want sentinel", err)
	}
	if len(got) != 0 {
		t.Fatalf("All partial = %v, want empty (nil results on error)", got)
	}
}

func TestFetchError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"n"}, [][]driver.Value{{int64(1)}, {int64(2)}})
	sentinel := errors.New("callback stop")
	err := sqlexec.Fetch(ctx, db, pg.Select(usersID).From(users), func(rows *sql.Rows) error {
		var n int64
		if err := rows.Scan(&n); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("Fetch err = %v, want sentinel", err)
	}
}

func TestExecBatch(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	res, err := sqlexec.ExecBatch(ctx, db,
		pg.InsertInto(users).Columns("name").Values("a"),
		pg.RawSQL("SET LOCAL x = ?", 1),
	)
	if err != nil {
		t.Fatalf("ExecBatch: %v", err)
	}
	if len(res) != 2 {
		t.Fatalf("results = %d, want 2", len(res))
	}
	assertLog(t, rec.snapshot(), []string{
		`EXEC INSERT INTO "users" ("name") VALUES ($1) [a]`,
		`EXEC SET LOCAL x = $1 [1]`,
	})
}

func TestExecBatchStopsOnRenderError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	_, err := sqlexec.ExecBatch(ctx, db,
		pg.RawSQL("UPDATE t SET a = 1"),
		pg.RawSQL("SELECT ?"),
	)
	if err == nil || !strings.Contains(err.Error(), "batch statement 1") {
		t.Fatalf("err = %v, want batch statement 1 error", err)
	}
	assertLog(t, rec.snapshot(), []string{`EXEC UPDATE t SET a = 1`})
}

func TestExecBatchStopsOnExecutionError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setFailOn("BOOM")

	_, err := sqlexec.ExecBatch(ctx, db,
		pg.RawSQL("BOOM"),
		pg.RawSQL("UPDATE t SET a = 1"),
	)
	if err == nil || !strings.Contains(err.Error(), "batch statement 0") {
		t.Fatalf("err = %v, want batch statement 0 error", err)
	}
	assertLog(t, rec.snapshot(), []string{`EXEC BOOM`})
}

func TestTxExecBatch(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		_, err := tx.ExecBatch(ctx, pg.RawSQL("UPDATE a SET x = 1"), pg.RawSQL("UPDATE b SET y = 2"))
		return err
	})
	if err != nil {
		t.Fatalf("WithTx ExecBatch: %v", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC UPDATE a SET x = 1",
		"EXEC UPDATE b SET y = 2",
		"COMMIT",
	})
}
