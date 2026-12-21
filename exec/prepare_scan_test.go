package exec_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

func TestPrepareStmtReuse(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	ps, err := sqlexec.Prepare(ctx, db, pg.Select(usersID, usersName).From(users).Where(usersID.Eq(int64(7))))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer ps.Close()

	const wantSQL = `SELECT "users"."id", "users"."name" FROM "users" WHERE "users"."id" = $1`
	gotSQL, gotArgs := ps.SQL()
	if gotSQL != wantSQL {
		t.Errorf("SQL = %q, want %q", gotSQL, wantSQL)
	}
	if !reflect.DeepEqual(gotArgs, []any{int64(7)}) {
		t.Errorf("args = %#v, want [7]", gotArgs)
	}
	// SQL() returns a copy of args.
	gotArgs[0] = int64(999)
	if _, again := ps.SQL(); !reflect.DeepEqual(again, []any{int64(7)}) {
		t.Errorf("args mutated after SQL(): %#v", again)
	}

	for i := 0; i < 2; i++ {
		if _, err := ps.Exec(ctx); err != nil {
			t.Fatalf("Stmt.Exec #%d: %v", i, err)
		}
	}

	rec.setRows([]string{"id", "name"}, [][]driver.Value{{int64(7), "bob"}})

	var id int64
	var name string
	if err := sqlexec.StmtQueryRowScan(ctx, ps, &id, &name); err != nil {
		t.Fatalf("StmtQueryRowScan: %v", err)
	}
	if id != 7 || name != "bob" {
		t.Errorf("scanned (%v, %q), want (7, bob)", id, name)
	}

	row := ps.QueryRow(ctx)
	if err := row.Scan(&id, &name); err != nil {
		t.Fatalf("Stmt.QueryRow: %v", err)
	}

	seen := 0
	if err := sqlexec.StmtFetch(ctx, ps, func(rows *sql.Rows) error {
		seen++
		var n string
		return rows.Scan(&id, &n)
	}); err != nil {
		t.Fatalf("StmtFetch: %v", err)
	}
	if seen != 1 {
		t.Errorf("StmtFetch rows = %d, want 1", seen)
	}

	rows, err := ps.Query(ctx)
	if err != nil {
		t.Fatalf("Stmt.Query: %v", err)
	}
	_ = rows.Close()

	// Every call reused the same rendered SQL and args.
	wantEntry := `EXEC ` + wantSQL + ` [7]`
	wantQuery := `QUERY ` + wantSQL + ` [7]`
	assertLog(t, rec.snapshot(), []string{
		wantEntry, wantEntry,
		wantQuery, // StmtQueryRowScan
		wantQuery, // QueryRow.Scan
		wantQuery, // StmtFetch
		wantQuery, // Stmt.Query
	})
}

func TestPrepareRenderErrorBeforeDB(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	_, err := sqlexec.Prepare(ctx, db, pg.Select(usersID).From(users).Where(
		// Raw with a placeholder but no argument fails at render time.
		squill.Raw("id = ?"),
	))
	if err == nil || !strings.Contains(err.Error(), "placeholder #1") {
		t.Fatalf("Prepare error = %v, want placeholder error", err)
	}
	if log := rec.snapshot(); len(log) != 0 {
		t.Errorf("driver log = %#v, want empty (error before DB)", log)
	}
}

type ScanBase struct {
	ID   int64 `db:"id"`
	Name string
}

type ScanUser struct {
	*ScanBase
	Email  *string
	Active bool
	Score  int64
	Nick   sql.NullString
	Skip   string `db:"-"`
	Extra  int
}

func TestStructAllAndStructScan(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)

	rec.setRows(
		[]string{"id", "name", "email", "active", "score", "nick"},
		[][]driver.Value{
			{int64(7), "bob", "bob@x", true, int64(10), "bobby"},
			{int64(8), "ann", nil, false, int64(20), nil},
		},
	)

	stmt := pg.Select(usersID).From(users)
	got, err := sqlexec.StructAll[ScanUser](ctx, db, stmt)
	if err != nil {
		t.Fatalf("StructAll: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	u := got[0]
	if u.ScanBase == nil || u.ID != 7 || u.Name != "bob" {
		t.Errorf("embedded fields = %+v", u.ScanBase)
	}
	if u.Email == nil || *u.Email != "bob@x" || !u.Active || u.Score != 10 {
		t.Errorf("row 0 = %+v", u)
	}
	if !u.Nick.Valid || u.Nick.String != "bobby" {
		t.Errorf("row 0 Nick = %+v", u.Nick)
	}
	if u.Skip != "" || u.Extra != 0 {
		t.Errorf("row 0 untagged/missing fields modified: %+v", u)
	}
	u2 := got[1]
	if u2.Email != nil || u2.Active || u2.Score != 20 || u2.Nick.Valid {
		t.Errorf("row 1 = %+v", u2)
	}
	if u2.ScanBase == nil || u2.ID != 8 {
		t.Errorf("row 1 embedded = %+v", u2.ScanBase)
	}

	// StructOne returns the first row.
	one, err := sqlexec.StructOne[ScanUser](ctx, db, stmt)
	if err != nil {
		t.Fatalf("StructOne: %v", err)
	}
	if one.ID != 7 || one.Name != "bob" {
		t.Errorf("StructOne = %+v", one)
	}
}

func TestStructScanErrors(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	stmt := pg.Select(usersID).From(users)

	// Unknown column.
	rec.setRows([]string{"id", "mystery"}, [][]driver.Value{{int64(1), "x"}})
	_, err := sqlexec.StructAll[ScanUser](ctx, db, stmt)
	if err == nil || !strings.Contains(err.Error(), "mystery") || !strings.Contains(err.Error(), "no field on") {
		t.Fatalf("unknown column error = %v", err)
	}

	// No rows -> sql.ErrNoRows for StructOne.
	rec.setRows([]string{"id"}, nil)
	_, err = sqlexec.StructOne[ScanUser](ctx, db, stmt)
	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("StructOne empty error = %v, want sql.ErrNoRows", err)
	}

	// Non-struct and pointer types.
	rec.setRows([]string{"id"}, [][]driver.Value{{int64(1)}})
	if _, err := sqlexec.StructAll[int](ctx, db, stmt); err == nil || !strings.Contains(err.Error(), "not a struct") {
		t.Errorf("non-struct error = %v", err)
	}
	if _, err := sqlexec.StructAll[*ScanUser](ctx, db, stmt); err == nil || !strings.Contains(err.Error(), "is a pointer") {
		t.Errorf("pointer type error = %v", err)
	}
}

func TestStmtAllWithStructScan(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	rec.setRows([]string{"id", "name"}, [][]driver.Value{{int64(1), "a"}, {int64(2), "b"}})

	ps, err := sqlexec.Prepare(ctx, db, pg.Select(usersID, usersName).From(users))
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	defer ps.Close()

	type row struct {
		ID   int64 `db:"id"`
		Name string
	}
	got, err := sqlexec.StmtAll(ctx, ps, sqlexec.StructScan[row])
	if err != nil {
		t.Fatalf("StmtAll: %v", err)
	}
	if len(got) != 2 || got[0].Name != "a" || got[1].ID != 2 {
		t.Errorf("StmtAll rows = %+v", got)
	}
}
