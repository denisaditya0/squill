package sqlcorpus

import (
	"slices"
	"testing"
)

func TestSplitStatementsPostgres(t *testing.T) {
	src := "\\set verbosity terse\n" +
		"-- a leading comment\n" +
		"SELECT 1;\n" +
		"CREATE FUNCTION f() RETURNS int AS $body$ SELECT 1; $body$ LANGUAGE sql;\n" +
		"SELECT E'a\\'b' AS v;\n" +
		"SELECT 'semi;colon', \"odd;ident\" FROM t;\n" +
		"SELECT 2 \\gset\n"

	got := splitStatements(src, postgresDialect, ";")
	want := []string{
		"SELECT 1",
		"CREATE FUNCTION f() RETURNS int AS $body$ SELECT 1; $body$ LANGUAGE sql",
		`SELECT E'a\'b' AS v`,
		`SELECT 'semi;colon', "odd;ident" FROM t`,
		"SELECT 2",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("statements mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestSplitStatementsNestedComments(t *testing.T) {
	got := splitStatements("SELECT 1 /* outer /* inner */ still */ , 2;", postgresDialect, ";")
	want := []string{"SELECT 1 , 2"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestSplitStatementsSQLiteQuoting(t *testing.T) {
	src := "SELECT [odd;name], `x;y` FROM t -- note\n;INSERT INTO t VALUES ('}');"
	got := splitStatements(src, sqliteDialect, ";")
	want := []string{
		"SELECT [odd;name], `x;y` FROM t",
		"INSERT INTO t VALUES ('}')",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("statements mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestSplitStatementsMySQLEscapes(t *testing.T) {
	src := "SELECT 'a\\';b';\n# note\nSELECT 2;"
	got := splitStatements(src, mysqlDialect, ";")
	want := []string{`SELECT 'a\';b'`, "SELECT 2"}
	if !slices.Equal(got, want) {
		t.Fatalf("statements mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestSplitStatementsCustomDelimiter(t *testing.T) {
	got := splitStatements("SELECT 1$$SELECT 2$$", mysqlDialect, "$$")
	want := []string{"SELECT 1", "SELECT 2"}
	if !slices.Equal(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
	// An empty delimiter must not loop forever.
	if got := splitStatements("SELECT 1;", mysqlDialect, ""); len(got) != 1 {
		t.Fatalf("empty delimiter: got %#v", got)
	}
}

func TestSplitStatementsFiltersHarnessText(t *testing.T) {
	src := "set x 1;puts hi;select * from t;INSERT INTO t VALUES (1);# comment\nlist a b"
	got := splitStatements(src, sqliteDialect, ";")
	want := []string{"select * from t", "INSERT INTO t VALUES (1)"}
	if !slices.Equal(got, want) {
		t.Fatalf("statement filter mismatch\n got: %#v\nwant: %#v", got, want)
	}
}

func TestDollarTag(t *testing.T) {
	cases := []struct {
		in   string
		tag  string
		n    int
		want bool
	}{
		{"$body$ rest", "$body$", 6, true},
		{"$$ rest", "$$", 2, true},
		{"$1 from t", "", 0, false},
		{"$", "", 0, false},
		{"$bad tag$", "", 0, false},
	}
	for _, c := range cases {
		tag, n := dollarTag(c.in)
		if tag != c.tag || n != c.n {
			t.Errorf("dollarTag(%q) = %q,%d want %q,%d", c.in, tag, n, c.tag, c.n)
		}
	}
}

func TestStripCopyData(t *testing.T) {
	src := "COPY t (a) FROM stdin;\n1\nINSERT INTO decoy VALUES (1);\n\\.\nSELECT 1;\n"
	got := extractStatements(src, Source{Dialect: DialectPostgreSQL})
	want := []string{"COPY t (a) FROM stdin", "SELECT 1"}
	if !slices.Equal(got, want) {
		t.Fatalf("copy data not dropped\n got: %#v\nwant: %#v", got, want)
	}
}
