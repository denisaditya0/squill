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

// ---------- PrepareTx ----------

func TestPrepareTxInsideTransaction(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		ps, err := sqlexec.PrepareTx(tx.Tx, pg.InsertInto(users).Columns("id", "name").Values(int64(1), "ada"))
		if err != nil {
			return err
		}
		gotSQL, gotArgs := ps.SQL()
		if gotSQL != `INSERT INTO "users" ("id", "name") VALUES ($1, $2)` {
			t.Errorf("PrepareTx SQL = %q", gotSQL)
		}
		if len(gotArgs) != 2 || gotArgs[0] != int64(1) || gotArgs[1] != "ada" {
			t.Errorf("PrepareTx args = %#v", gotArgs)
		}
		if _, err := ps.Exec(ctx); err != nil {
			return err
		}
		return ps.Close()
	})
	if err != nil {
		t.Fatalf("PrepareTx inside tx: %v", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		`EXEC INSERT INTO "users" ("id", "name") VALUES ($1, $2) [1 ada]`,
		"COMMIT",
	})
}

func TestPrepareTxRenderErrorBeforeDB(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		_, err := sqlexec.PrepareTx(tx.Tx, pg.RawSQL("SELECT ?"))
		return err
	})
	if err == nil {
		t.Fatal("expected render error from PrepareTx")
	}
	if n := rec.prepareCount(); n != 0 {
		t.Errorf("prepares = %d, want 0 (render error must precede any DB call)", n)
	}
	assertLog(t, rec.snapshot(), []string{"BEGIN", "ROLLBACK"})
}

func TestPrepareTxPrepareError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setFailPrepareOn("INSERT")

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		_, err := sqlexec.PrepareTx(tx.Tx, pg.InsertInto(users).Columns("name").Values("x"))
		return err
	})
	if err == nil || !strings.Contains(err.Error(), "fake prepare failure") {
		t.Fatalf("PrepareTx error = %v, want fake prepare failure", err)
	}
}

func TestPreparePrepareError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setFailPrepareOn("SELECT")

	_, err := sqlexec.Prepare(ctx, db, pg.Select(usersID).From(users))
	if err == nil || !strings.Contains(err.Error(), "fake prepare failure") {
		t.Fatalf("Prepare error = %v, want fake prepare failure", err)
	}
}

func TestPrepareRenderErrorNoPrepares(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	_, err := sqlexec.Prepare(ctx, db, pg.RawSQL("SELECT ?"))
	if err == nil {
		t.Fatal("expected render error from Prepare")
	}
	if n := rec.prepareCount(); n != 0 {
		t.Errorf("prepares = %d, want 0", n)
	}
}

// ---------- StmtAll / StmtFetch error paths ----------

func TestStmtAllErrorPaths(t *testing.T) {
	ctx := context.Background()

	// Query error.
	db, rec := openFake(t)
	rec.setFailOn("SELECT")
	ps, err := sqlexec.Prepare(ctx, db, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if _, err := sqlexec.StmtAll(ctx, ps, func(rows *sql.Rows) (int64, error) {
		var n int64
		return n, rows.Scan(&n)
	}); err == nil || !strings.Contains(err.Error(), "fake query failure") {
		t.Errorf("StmtAll query error = %v, want fake query failure", err)
	}

	// rows.Err() error: row width does not match the scan destination.
	rec.setFailOn("")
	rec.setRows([]string{"id"}, [][]driver.Value{{int64(1), int64(2)}})
	if _, err := sqlexec.StmtAll(ctx, ps, func(rows *sql.Rows) (int64, error) {
		var n int64
		return n, rows.Scan(&n)
	}); err == nil || !strings.Contains(err.Error(), "fake rows") {
		t.Errorf("StmtAll rows.Err error = %v, want fake rows error", err)
	}
	_ = ps.Close()

	// Scan-function error.
	db2, rec2 := openFake(t)
	rec2.setRows([]string{"id"}, [][]driver.Value{{int64(1)}})
	ps2, err := sqlexec.Prepare(ctx, db2, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer ps2.Close()
	sentinel := errors.New("scan boom")
	if _, err := sqlexec.StmtAll(ctx, ps2, func(rows *sql.Rows) (int64, error) {
		return 0, sentinel
	}); !errors.Is(err, sentinel) {
		t.Errorf("StmtAll scan error = %v, want sentinel", err)
	}
}

func TestStmtFetchErrorPaths(t *testing.T) {
	ctx := context.Background()

	// Query error.
	db, rec := openFake(t)
	rec.setFailOn("SELECT")
	ps, err := sqlexec.Prepare(ctx, db, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if err := sqlexec.StmtFetch(ctx, ps, func(rows *sql.Rows) error { return nil }); err == nil || !strings.Contains(err.Error(), "fake query failure") {
		t.Errorf("StmtFetch query error = %v, want fake query failure", err)
	}
	_ = ps.Close()

	// Callback error.
	db2, rec2 := openFake(t)
	rec2.setRows([]string{"id"}, [][]driver.Value{{int64(1)}})
	ps2, err := sqlexec.Prepare(ctx, db2, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer ps2.Close()
	sentinel := errors.New("callback boom")
	if err := sqlexec.StmtFetch(ctx, ps2, func(rows *sql.Rows) error { return sentinel }); !errors.Is(err, sentinel) {
		t.Errorf("StmtFetch callback error = %v, want sentinel", err)
	}
}

func TestStmtQueryRowScanPrepared(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"id"}, [][]driver.Value{{int64(42)}})

	ps, err := sqlexec.Prepare(ctx, db, pg.Select(usersID).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer ps.Close()

	var n int64
	if err := sqlexec.StmtQueryRowScan(ctx, ps, &n); err != nil {
		t.Fatalf("StmtQueryRowScan: %v", err)
	}
	if n != 42 {
		t.Fatalf("StmtQueryRowScan n = %d, want 42", n)
	}

	rec.setRows(nil, nil)
	if err := sqlexec.StmtQueryRowScan(ctx, ps, &n); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("StmtQueryRowScan no rows = %v, want sql.ErrNoRows", err)
	}
}

// ---------- render-error paths in Query / QueryRow / QueryRowScan / tx.Query ----------

func TestRenderErrorPaths(t *testing.T) {
	ctx := context.Background()
	db, _ := openFake(t)
	bad := pg.RawSQL("SELECT ?") // placeholder without argument -> render error

	if _, err := sqlexec.Query(ctx, db, bad); err == nil {
		t.Error("Query: expected render error")
	}
	if _, err := sqlexec.QueryRow(ctx, db, bad); err == nil {
		t.Error("QueryRow: expected render error")
	}
	var n int64
	if err := sqlexec.QueryRowScan(ctx, db, bad, &n); err == nil {
		t.Error("QueryRowScan: expected render error")
	}

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		_, err := tx.Query(ctx, bad)
		return err
	})
	if err == nil {
		t.Error("tx.Query: expected render error")
	}
}

// ---------- WithConnTx ----------

func TestWithConnTxCommit(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("db.Conn: %v", err)
	}
	defer conn.Close()

	err = sqlexec.WithConnTx(ctx, conn, nil, func(tx *sqlexec.Tx) error {
		if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("conn")); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithConnTx: %v", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		`EXEC INSERT INTO "users" ("name") VALUES ($1) [conn]`,
		"COMMIT",
	})
}

func TestWithConnTxRollbackOnError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	sentinel := errors.New("conn boom")

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("db.Conn: %v", err)
	}
	defer conn.Close()

	err = sqlexec.WithConnTx(ctx, conn, &sql.TxOptions{}, func(tx *sqlexec.Tx) error {
		if _, err := tx.Exec(ctx, pg.RawSQL("DELETE FROM users")); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithConnTx error = %v, want %v", err, sentinel)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC DELETE FROM users",
		"ROLLBACK",
	})
}

func TestWithConnTxRollbackOnPanic(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatalf("db.Conn: %v", err)
	}
	defer conn.Close()

	func() {
		defer func() {
			if r := recover(); r != "kaboom" {
				t.Fatalf("unexpected recovered value: %v", r)
			}
		}()
		_ = sqlexec.WithConnTx(ctx, conn, nil, func(tx *sqlexec.Tx) error {
			panic("kaboom")
		})
	}()

	assertLog(t, rec.snapshot(), []string{"BEGIN", "ROLLBACK"})
}

// ---------- All / Fetch query-error paths ----------

func TestAllAndFetchQueryError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	scan := func(rows *sql.Rows) (int64, error) {
		var n int64
		return n, rows.Scan(&n)
	}

	// Query error on All and Fetch.
	rec.setFailOn("SELECT")
	if _, err := sqlexec.All(ctx, db, pg.Select(usersID).From(users), scan); err == nil || !strings.Contains(err.Error(), "fake query failure") {
		t.Errorf("All query error = %v, want fake query failure", err)
	}
	if err := sqlexec.Fetch(ctx, db, pg.Select(usersID).From(users), func(rows *sql.Rows) error { return nil }); err == nil || !strings.Contains(err.Error(), "fake query failure") {
		t.Errorf("Fetch query error = %v, want fake query failure", err)
	}

	// rows.Err() error on All: row width does not match the scan destination.
	rec.setFailOn("")
	rec.setRows([]string{"id"}, [][]driver.Value{{int64(1), int64(2)}})
	if _, err := sqlexec.All(ctx, db, pg.Select(usersID).From(users), scan); err == nil || !strings.Contains(err.Error(), "fake rows") {
		t.Errorf("All rows.Err error = %v, want fake rows error", err)
	}
}

// ---------- WithSavepoint / Release ----------

func TestWithSavepointCommitsOnSuccess(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		return tx.WithSavepoint(ctx, "sp_ok", func(inner *sqlexec.Tx) error {
			_, err := inner.Exec(ctx, pg.RawSQL("UPDATE counters SET n = 1"))
			return err
		})
	})
	if err != nil {
		t.Fatalf("WithSavepoint: %v", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp_ok",
		"EXEC UPDATE counters SET n = 1",
		"EXEC RELEASE SAVEPOINT sp_ok",
		"COMMIT",
	})
}

func TestWithSavepointRollsBackOnError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	sentinel := errors.New("sp boom")

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		return tx.WithSavepoint(ctx, "sp_err", func(inner *sqlexec.Tx) error {
			if _, err := inner.Exec(ctx, pg.RawSQL("DELETE FROM users")); err != nil {
				return err
			}
			return sentinel
		})
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithSavepoint error = %v, want %v", err, sentinel)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp_err",
		"EXEC DELETE FROM users",
		"EXEC ROLLBACK TO SAVEPOINT sp_err",
		"ROLLBACK",
	})
}

func TestWithSavepointRollsBackOnPanic(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	func() {
		defer func() {
			if r := recover(); r != "sp kaboom" {
				t.Fatalf("unexpected recovered value: %v", r)
			}
		}()
		_ = sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
			return tx.WithSavepoint(ctx, "sp_panic", func(inner *sqlexec.Tx) error {
				panic("sp kaboom")
			})
		})
	}()

	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp_panic",
		"EXEC ROLLBACK TO SAVEPOINT sp_panic",
		"ROLLBACK",
	})
}

func TestWithSavepointSavepointCreateFails(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setFailOn("SAVEPOINT")

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		return tx.WithSavepoint(ctx, "sp_fail", func(inner *sqlexec.Tx) error { return nil })
	})
	if err == nil || !strings.Contains(err.Error(), "fake exec failure") {
		t.Fatalf("WithSavepoint savepoint-create error = %v, want fake exec failure", err)
	}
	assertLog(t, rec.snapshot(), []string{"BEGIN", "EXEC SAVEPOINT sp_fail", "ROLLBACK"})
}

func TestWithSavepointInvalidName(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		return tx.WithSavepoint(ctx, "1bad; DROP TABLE users", func(inner *sqlexec.Tx) error {
			return nil
		})
	})
	if err == nil || !strings.Contains(err.Error(), "invalid savepoint name") {
		t.Fatalf("WithSavepoint invalid name error = %v, want invalid savepoint name", err)
	}
	// Rejected before touching the DB; the surrounding transaction still rolled back.
	assertLog(t, rec.snapshot(), []string{"BEGIN", "ROLLBACK"})
}

func TestReleaseSavepoint(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		if err := tx.Savepoint(ctx, "sp_rel"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, pg.RawSQL("INSERT INTO log VALUES (1)")); err != nil {
			return err
		}
		return tx.Release(ctx, "sp_rel")
	})
	if err != nil {
		t.Fatalf("WithTx Release: %v", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp_rel",
		"EXEC INSERT INTO log VALUES (1)",
		"EXEC RELEASE SAVEPOINT sp_rel",
		"COMMIT",
	})

	// Invalid names are rejected before touching the DB.
	err = sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		return tx.Release(ctx, "x; DROP TABLE users")
	})
	if err == nil || !strings.Contains(err.Error(), "invalid savepoint name") {
		t.Fatalf("Release invalid name error = %v, want invalid savepoint name", err)
	}
	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp_rel",
		"EXEC INSERT INTO log VALUES (1)",
		"EXEC RELEASE SAVEPOINT sp_rel",
		"COMMIT",
		"BEGIN",
		"ROLLBACK",
	})
}
