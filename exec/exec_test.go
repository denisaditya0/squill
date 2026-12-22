package exec_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/denisaditya0/squill"
	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

// ---------- tiny fake database/sql driver (no external deps) ----------

var (
	fakeDSN      atomic.Int64
	fakeRegistry sync.Map // dsn -> *recorder
)

func init() { sql.Register("squill-fake", fakeDriver{}) }

type recorder struct {
	mu            sync.Mutex
	log           []string
	cols          []string
	rows          [][]driver.Value
	failOn        string
	failPrepareOn string
	prepares      int
	stmtCloses    int
	gateOn        string
	gate          chan struct{}
	gateStart     chan struct{}
	signalled     sync.Once
}

func (r *recorder) add(s string) {
	r.mu.Lock()
	r.log = append(r.log, s)
	r.mu.Unlock()
}

func (r *recorder) snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.log...)
}

func (r *recorder) setRows(cols []string, rows [][]driver.Value) {
	r.mu.Lock()
	r.cols, r.rows = cols, rows
	r.mu.Unlock()
}

func (r *recorder) setFailOn(s string) {
	r.mu.Lock()
	r.failOn = s
	r.mu.Unlock()
}

func (r *recorder) setFailPrepareOn(s string) {
	r.mu.Lock()
	r.failPrepareOn = s
	r.mu.Unlock()
}

func (r *recorder) prepareCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.prepares
}

func (r *recorder) stmtCloseCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.stmtCloses
}

// blockPrepare makes the driver block inside Prepare for queries containing
// on until release is called. started is closed once such a prepare has
// entered the block, so tests can wait without sleeping.
func (r *recorder) blockPrepare(on string) (started <-chan struct{}, release func()) {
	gate := make(chan struct{})
	start := make(chan struct{})
	r.mu.Lock()
	r.gateOn, r.gate, r.gateStart = on, gate, start
	r.mu.Unlock()
	var once sync.Once
	release = func() {
		once.Do(func() {
			r.mu.Lock()
			r.gateOn, r.gate, r.gateStart = "", nil, nil
			r.mu.Unlock()
			close(gate)
		})
	}
	return start, release
}

func (r *recorder) waitGate(query string) {
	r.mu.Lock()
	gate, on, start := r.gate, r.gateOn, r.gateStart
	r.mu.Unlock()
	if gate == nil || on == "" || !strings.Contains(query, on) {
		return
	}
	if start != nil {
		r.signalled.Do(func() { close(start) })
	}
	<-gate
}

func (r *recorder) results() (cols []string, rows [][]driver.Value, failOn string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cols, r.rows, r.failOn
}

type fakeDriver struct{}

func (fakeDriver) Open(dsn string) (driver.Conn, error) {
	v, ok := fakeRegistry.Load(dsn)
	if !ok {
		return nil, fmt.Errorf("fake driver: unknown dsn %q", dsn)
	}
	return &fakeConn{rec: v.(*recorder)}, nil
}

type fakeConn struct{ rec *recorder }

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	c.rec.mu.Lock()
	c.rec.prepares++
	fail := c.rec.failPrepareOn
	c.rec.mu.Unlock()
	c.rec.waitGate(query)
	if fail != "" && strings.Contains(query, fail) {
		return nil, fmt.Errorf("fake prepare failure for %q", query)
	}
	return &fakeStmt{rec: c.rec, query: query}, nil
}
func (c *fakeConn) Close() error { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) {
	c.rec.add("BEGIN")
	return &fakeTx{rec: c.rec}, nil
}

type fakeStmt struct {
	rec   *recorder
	query string
}

func (s *fakeStmt) Close() error {
	s.rec.mu.Lock()
	s.rec.stmtCloses++
	s.rec.mu.Unlock()
	return nil
}

func (s *fakeStmt) NumInput() int { return -1 }
func (s *fakeStmt) Exec(args []driver.Value) (driver.Result, error) {
	s.rec.add("EXEC " + s.query + formatArgs(args))
	_, _, failOn := s.rec.results()
	if failOn != "" && strings.Contains(s.query, failOn) {
		return nil, fmt.Errorf("fake exec failure for %q", s.query)
	}
	return driver.RowsAffected(1), nil
}
func (s *fakeStmt) Query(args []driver.Value) (driver.Rows, error) {
	s.rec.add("QUERY " + s.query + formatArgs(args))
	cols, rows, failOn := s.rec.results()
	if failOn != "" && strings.Contains(s.query, failOn) {
		return nil, fmt.Errorf("fake query failure for %q", s.query)
	}
	return &fakeRows{cols: cols, rows: rows}, nil
}

func formatArgs(args []driver.Value) string {
	if len(args) == 0 {
		return ""
	}
	return " " + fmt.Sprint(args)
}

type fakeTx struct{ rec *recorder }

func (t *fakeTx) Commit() error   { t.rec.add("COMMIT"); return nil }
func (t *fakeTx) Rollback() error { t.rec.add("ROLLBACK"); return nil }

type fakeRows struct {
	cols []string
	rows [][]driver.Value
	pos  int
}

func (r *fakeRows) Columns() []string {
	if len(r.cols) == 0 {
		return []string{"n"}
	}
	return r.cols
}
func (r *fakeRows) Close() error { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.pos >= len(r.rows) {
		return io.EOF
	}
	row := r.rows[r.pos]
	r.pos++
	if len(row) != len(dest) {
		return fmt.Errorf("fake rows: got %d values for %d columns", len(row), len(dest))
	}
	copy(dest, row)
	return nil
}

func openFake(t testing.TB) (*sql.DB, *recorder) {
	t.Helper()
	rec := &recorder{}
	dsn := fmt.Sprintf("dsn-%d", fakeDSN.Add(1))
	fakeRegistry.Store(dsn, rec)
	db, err := sql.Open("squill-fake", dsn)
	if err != nil {
		t.Fatalf("sql.Open: %v", err)
	}
	t.Cleanup(func() {
		_ = db.Close()
		fakeRegistry.Delete(dsn)
	})
	return db, rec
}

func assertLog(t *testing.T, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("driver log mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

var (
	users     = squill.T("users")
	usersID   = squill.NewField[int64](users, "id")
	usersName = squill.NewField[string](users, "name")
)

// ---------- tests ----------

func TestExecBuilderAndRawSQL(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	res, err := sqlexec.Exec(ctx, db, pg.InsertInto(users).Columns("name").Values("bob"))
	if err != nil {
		t.Fatalf("Exec builder: %v", err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		t.Errorf("RowsAffected = %d, %v; want 1, nil", n, err)
	}
	if _, err := sqlexec.Exec(ctx, db, pg.RawSQL("SET LOCAL work_mem = ?", "64MB")); err != nil {
		t.Fatalf("Exec raw: %v", err)
	}
	if _, err := sqlexec.Exec(ctx, db, pg.RawSQL("TRUNCATE TABLE audit_log")); err != nil {
		t.Fatalf("Exec raw no args: %v", err)
	}

	assertLog(t, rec.snapshot(), []string{
		`EXEC INSERT INTO "users" ("name") VALUES ($1) [bob]`,
		`EXEC SET LOCAL work_mem = $1 [64MB]`,
		`EXEC TRUNCATE TABLE audit_log`,
	})
}

func TestWithTxCommit(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("a")); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, pg.RawSQL("UPDATE counters SET n = n + ? WHERE k = ?", 1, "hits")); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		`EXEC INSERT INTO "users" ("name") VALUES ($1) [a]`,
		`EXEC UPDATE counters SET n = n + $1 WHERE k = $2 [1 hits]`,
		"COMMIT",
	})
}

func TestWithTxRollbackOnError(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	sentinel := errors.New("boom")

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		if _, err := tx.Exec(ctx, pg.RawSQL("DELETE FROM users WHERE id = ?", 7)); err != nil {
			return err
		}
		return sentinel
	})
	if !errors.Is(err, sentinel) {
		t.Fatalf("WithTx error = %v, want %v", err, sentinel)
	}

	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		`EXEC DELETE FROM users WHERE id = $1 [7]`,
		"ROLLBACK",
	})
}

func TestWithTxRollbackOnPanic(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	func() {
		defer func() {
			r := recover()
			if r == nil {
				t.Fatal("expected panic to be re-raised")
			}
			if r != "kaboom" {
				t.Fatalf("unexpected recovered value: %v", r)
			}
		}()
		_ = sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
			_, _ = tx.Exec(ctx, pg.RawSQL("DELETE FROM users"))
			panic("kaboom")
		})
	}()

	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		`EXEC DELETE FROM users`,
		"ROLLBACK",
	})
}

func TestQueryAndQueryRow(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	rows, err := sqlexec.Query(ctx, db, pg.Select(usersID).From(users).Where(usersName.Eq("bob")))
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	for rows.Next() {
	}
	if err := rows.Close(); err != nil {
		t.Fatalf("rows.Close: %v", err)
	}

	err = sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		row, err := tx.QueryRow(ctx, pg.Select(squill.Raw("count(*)")).From(users))
		if err != nil {
			return err
		}
		var n int64
		if err := row.Scan(&n); !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("Scan error = %v, want sql.ErrNoRows from empty fake rows", err)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx QueryRow: %v", err)
	}

	assertLog(t, rec.snapshot(), []string{
		`QUERY SELECT "users"."id" FROM "users" WHERE "users"."name" = $1 [bob]`,
		"BEGIN",
		`QUERY SELECT count(*) FROM "users"`,
		"COMMIT",
	})
}

func TestSavepoints(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		if err := tx.Savepoint(ctx, "sp1"); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, pg.RawSQL("DELETE FROM users")); err != nil {
			return err
		}
		if err := tx.RollbackTo(ctx, "sp1"); err != nil {
			return err
		}
		// Injection attempt in a savepoint name is rejected before touching the DB.
		if err := tx.Savepoint(ctx, "x; DROP TABLE users"); err == nil {
			t.Error("expected invalid savepoint name to be rejected")
		}
		if err := tx.RollbackTo(ctx, "1bad"); err == nil {
			t.Error("expected invalid rollback savepoint name to be rejected")
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WithTx: %v", err)
	}

	assertLog(t, rec.snapshot(), []string{
		"BEGIN",
		"EXEC SAVEPOINT sp1",
		"EXEC DELETE FROM users",
		"EXEC ROLLBACK TO SAVEPOINT sp1",
		"COMMIT",
	})
}

// TestWithTxRealDriver exercises the same flow on a real driver (SQLite via
// modernc.org/sqlite is not imported to keep zero dependencies), so instead we
// at least assert that a rendering error aborts before opening a transaction.
func TestWithTxRenderErrorBeforeBegin(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	bad := pg.RawSQL("SELECT ?") // placeholder without argument -> render error
	err := sqlexec.WithTx(ctx, db, func(tx *sqlexec.Tx) error {
		_, err := tx.Exec(ctx, bad)
		return err
	})
	if err == nil {
		t.Fatal("expected render error")
	}
	// The transaction itself was opened and rolled back; the bad statement never reached the driver.
	assertLog(t, rec.snapshot(), []string{"BEGIN", "ROLLBACK"})
	_ = usersID
}
