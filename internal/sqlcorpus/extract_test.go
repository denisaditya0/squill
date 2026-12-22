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
DELIMITER //;
CREATE TRIGGER tr BEFORE INSERT ON t1 FOR EACH ROW BEGIN SET NEW.a = 1; END//
DELIMITER ;//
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
	src := "--delimiter $$\nSELECT 1$$\nDELIMITER ;$$\nSELECT 2;\n"
	chunks := mysqlChunks(src)
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d: %#v", len(chunks), chunks)
	}
	if chunks[0].delim != "$$" || chunks[1].delim != ";" {
		t.Fatalf("delimiters = %q, %q", chunks[0].delim, chunks[1].delim)
	}
}

func TestDelimiterDirective(t *testing.T) {
	cases := []struct {
		line, cur, want string
		ok              bool
	}{
		{"delimiter //;", ";", "//", true},
		{"DELIMITER ;//", "//", ";", true},
		{"delimiter |;", ";", "|", true},
		{"delimiter ;|", "|", ";", true},
		{"--delimiter $$", ";", "$$", true},
		{"-- delimiter !", ";", "!", true},
		{"delimiter ;;", ";", ";", true},
		{"delimiter", ";", "", false},
		{"delimiter ", ";", "", false},
		{"--delimiter", ";", "", false},
		{"-- not a directive", ";", "", false},
		{"delimiterx //", ";", "", false},
		{"select 1", ";", "", false},
	}
	for _, c := range cases {
		got, ok := delimiterDirective(c.line, c.cur)
		if ok != c.ok || got != c.want {
			t.Errorf("delimiterDirective(%q, %q) = %q, %v want %q, %v", c.line, c.cur, got, ok, c.want, c.ok)
		}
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

func TestMySQLBlockOpenerDoesNotEatSQL(t *testing.T) {
	// A literal wrapped across lines ends one line with "{" - dropping it would
	// corrupt the INSERT.
	src := "INSERT INTO t VALUES ('{\nmulti-line}', 2);\nif ($x) {\n  SELECT 1;\n}\n"
	got := extractStatements(src, Source{Dialect: DialectMySQL})
	want := []string{"INSERT INTO t VALUES ('{\nmulti-line}', 2)", "SELECT 1"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	if !isMySQLBlockOpener("if ($x) {") || isMySQLBlockOpener("select 1 {") {
		t.Fatal("block opener detection is wrong")
	}
}

func TestCopyPayloadInsideDollarBodySurvives(t *testing.T) {
	// A function body may mention COPY ... stdin; only a top-level COPY has a
	// payload, so the body must not swallow the following statements.
	src := "CREATE FUNCTION f() RETURNS int AS $$\nBEGIN\n  -- copy t from stdin;\n  RETURN 1;\nEND;\n$$ LANGUAGE plpgsql;\nSELECT 'after';\n"
	got := extractStatements(src, Source{Dialect: DialectPostgreSQL})
	if len(got) != 2 || got[1] != "SELECT 'after'" {
		t.Fatalf("got %#v", got)
	}
}

func TestSkipCopyDataWithoutTerminator(t *testing.T) {
	const unterminated = "1\n2\n"
	if got := skipCopyData(unterminated, 0); got != len(unterminated) {
		t.Fatalf("skipCopyData without terminator = %d want %d", got, len(unterminated))
	}
	if got := skipCopyData("1\n\\.\nSELECT 1;\n", 0); got != 5 {
		t.Fatalf("skipCopyData = %d", got)
	}
}

func TestExtractStatementsUnknownDialect(t *testing.T) {
	if got := extractStatements("SELECT 1;", Source{Dialect: "db2"}); got != nil {
		t.Fatalf("got %#v", got)
	}
}
