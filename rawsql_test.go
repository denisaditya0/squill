package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestRawSQL(t *testing.T) {
	check(t, "pg", pg.RawSQL("SET LOCAL work_mem = ?", "64MB"),
		`SET LOCAL work_mem = $1`, []any{"64MB"})

	check(t, "mysql", mysql.RawSQL("UPDATE t SET n = n + ? WHERE k = ?", 1, "x"),
		"UPDATE t SET n = n + ? WHERE k = ?", []any{1, "x"})

	check(t, "sqlite", sqlite.RawSQL("ANALYZE"),
		`ANALYZE`, nil)

	check(t, "oracle", oracle.RawSQL("BEGIN proc(?); END;", 7),
		`BEGIN proc(:1); END;`, []any{7})

	// Literal question marks still use the ?? escape.
	check(t, "pg literal ?", pg.RawSQL("SELECT data ??| array[?]", "k"),
		`SELECT data ?| array[$1]`, []any{"k"})
}

func TestRawSQLArgMismatch(t *testing.T) {
	if _, _, err := pg.RawSQL("a = ? AND b = ?", 1).ToSQL(); err == nil {
		t.Fatal("expected error for missing RawSQL arg")
	}
	if _, _, err := pg.RawSQL("a = ?", 1, 2).ToSQL(); err == nil {
		t.Fatal("expected error for extra RawSQL arg")
	}
}
