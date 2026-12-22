package exec_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"fmt"
	"io"
	"sync"

	"github.com/denisaditya0/squill"
	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

// The examples below use a tiny in-file database/sql driver (no third-party
// dependencies) that returns two fixed users. It demonstrates the exec layer
// contract without touching a real database.

type exampleDriver struct{}

func (exampleDriver) Open(string) (driver.Conn, error) { return exampleConn{}, nil }

type exampleConn struct{}

func (exampleConn) Prepare(string) (driver.Stmt, error) { return exampleStmt{}, nil }
func (exampleConn) Close() error                        { return nil }
func (exampleConn) Begin() (driver.Tx, error) {
	return nil, fmt.Errorf("examples: transactions not supported")
}

func (exampleConn) QueryContext(context.Context, string, []driver.NamedValue) (driver.Rows, error) {
	return &exampleRows{}, nil
}

type exampleStmt struct{}

func (exampleStmt) Close() error  { return nil }
func (exampleStmt) NumInput() int { return -1 }
func (exampleStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (exampleStmt) Query([]driver.Value) (driver.Rows, error) { return &exampleRows{}, nil }

type exampleRows struct {
	i int
}

func (exampleRows) Columns() []string { return []string{"id", "name"} }
func (exampleRows) Close() error      { return nil }
func (r *exampleRows) Next(dest []driver.Value) error {
	switch r.i {
	case 0:
		dest[0], dest[1] = int64(1), "alice"
	case 1:
		dest[0], dest[1] = int64(2), "bob"
	default:
		return io.EOF
	}
	r.i++
	return nil
}

var exampleDriverOnce sync.Once

func openExampleDB() *sql.DB {
	exampleDriverOnce.Do(func() { sql.Register("squill_example", exampleDriver{}) })
	db, err := sql.Open("squill_example", "")
	if err != nil {
		panic(err)
	}
	return db
}

type exampleUser struct {
	ID   int64  `db:"id"`
	Name string `db:"name"`
}

func Example_structAll() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")

	db := openExampleDB()
	defer db.Close()

	rows, err := sqlexec.StructAll[exampleUser](context.Background(), db,
		pg.Default.Select(id, name).From(users).OrderBy(squill.Asc(id)))
	if err != nil {
		panic(err)
	}
	fmt.Printf("%+v\n", rows)
	// Output:
	// [{ID:1 Name:alice} {ID:2 Name:bob}]
}

func Example_prepare() {
	users := squill.T("users")
	id := squill.NewField[int64](users, "id")
	name := squill.NewField[string](users, "name")

	db := openExampleDB()
	defer db.Close()

	stmt, err := sqlexec.Prepare(context.Background(), db,
		pg.Default.Select(id, name).From(users).Where(id.Eq(int64(7))))
	if err != nil {
		panic(err)
	}
	defer stmt.Close()

	sqlText, args := stmt.SQL()
	fmt.Println(sqlText)
	fmt.Println(args)

	rows, err := sqlexec.StmtAll(context.Background(), stmt, sqlexec.StructScan[exampleUser])
	if err != nil {
		panic(err)
	}
	fmt.Printf("%+v\n", rows)
	// Output:
	// SELECT "users"."id", "users"."name" FROM "users" WHERE "users"."id" = $1
	// [7]
	// [{ID:1 Name:alice} {ID:2 Name:bob}]
}
