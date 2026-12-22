package sqlcorpus

import (
	"slices"
	"testing"
)

const sqliteFixture = `# a SQLite regression test file
#
# The SQL lives inside brace blocks, nested three deep.

do_test select1-1.1 {
  execsql {
    CREATE TABLE t1(a,b);
    INSERT INTO t1 VALUES(1,2);
    SELECT a FROM t1;
  }
  db eval {SELECT * FROM t1}
}

execsql2 {SELECT 'x{y}' AS c}

execsql "SELECT 1"

catchsql {
  SELECT * FROM missing;
}
`

func TestExtractSQLite(t *testing.T) {
	got := extractStatements(sqliteFixture, Source{Dialect: DialectSQLite})
	want := []string{
		"INSERT INTO t1 VALUES(1,2)",
		"SELECT a FROM t1",
		"CREATE TABLE t1(a,b)",
		"SELECT * FROM t1",
		"SELECT 'x{y}' AS c",
		"SELECT * FROM missing",
		"SELECT 1",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("sqlite extraction mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestSQLiteBlocksHandlesEscapedBraces(t *testing.T) {
	blocks := sqliteBlocks("execsql {SELECT 'a\\}b'}\n")
	if len(blocks) != 1 {
		t.Fatalf("blocks = %#v", blocks)
	}
}

const mysqlFixture = `-- source include/have_innodb.inc
--disable_warnings
DROP TABLE IF EXISTS t1;
let $x = 1;
CREATE TABLE t1 (a INT);
INSERT INTO t1 VALUES (1);
if ($x) {
  SELECT * FROM t1 WHERE a = $x;
}
DELIMITER ;;
CREATE TRIGGER tr BEFORE INSERT ON t1 FOR EACH ROW BEGIN SET NEW.a = 1; END ;;
DELIMITER ;
SELECT 2;
`

func TestExtractMySQL(t *testing.T) {
	got := extractStatements(mysqlFixture, Source{Dialect: DialectMySQL})
	want := []string{
		"DROP TABLE IF EXISTS t1",
		"CREATE TABLE t1 (a INT)",
		"INSERT INTO t1 VALUES (1)",
		"SELECT * FROM t1 WHERE a = $x",
		"CREATE TRIGGER tr BEFORE INSERT ON t1 FOR EACH ROW BEGIN SET NEW.a = 1; END",
		"SELECT 2",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("mysql extraction mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestMySQLDelimiterVariants(t *testing.T) {
	src := "--delimiter $$\nSELECT 1$$\nDELIMITER ;\nSELECT 2;\n"
	chunks := mysqlChunks(src)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d: %#v", len(chunks), chunks)
	}
	if chunks[0].delim != "$$" || chunks[1].delim != ";" {
		t.Fatalf("delimiters = %q, %q", chunks[0].delim, chunks[1].delim)
	}
}

func TestExtractStatementsDedupesExactDuplicates(t *testing.T) {
	// Both brace layers contain the same statement; it must appear once.
	src := "do_test x { execsql {SELECT 1} }\n"
	got := extractStatements(src, Source{Dialect: DialectSQLite})
	if len(got) != 1 || got[0] != "SELECT 1" {
		t.Fatalf("got %#v", got)
	}
}

func TestExtractStatementsUnknownDialect(t *testing.T) {
	if got := extractStatements("SELECT 1;", Source{Dialect: "db2"}); got != nil {
		t.Fatalf("got %#v", got)
	}
}
