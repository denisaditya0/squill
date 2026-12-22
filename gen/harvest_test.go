package gen

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestHarvestSQLPostgres(t *testing.T) {
	q, err := HarvestSQL("postgresql", nil)
	if err != nil {
		t.Fatalf("HarvestSQL: %v", err)
	}
	for _, want := range []string{
		"#squill-harvest/1",
		"format_type(a.atttypid, a.atttypmod)",
		"pg_index",
		"n.nspname IN ('public')",
		"concat_ws(chr(9)",
		"a.attnotnull",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("harvest SQL missing %q:\n%s", want, q)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(q), ";") {
		t.Error("harvest SQL should end with a semicolon")
	}
}

func TestHarvestSQLSchemaHandling(t *testing.T) {
	q, err := HarvestSQL("postgresql", []string{"o'brien", "audit"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, `'o''brien'`) {
		t.Errorf("schema literal not escaped:\n%s", q)
	}
	if !strings.Contains(q, `n.nspname IN ('o''brien', 'audit')`) {
		t.Errorf("schema filter missing both names:\n%s", q)
	}

	q, err = HarvestSQL("postgresql", []string{"*"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "NOT IN ('pg_catalog', 'information_schema')") {
		t.Errorf("star filter missing system-schema exclusion:\n%s", q)
	}

	q, err = HarvestSQL("postgresql", []string{"*", "audit"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "NOT IN ('audit')") {
		t.Errorf("star+explicit should exclude the explicit schema too:\n%s", q)
	}
}

func TestHarvestSQLErrors(t *testing.T) {
	if _, err := HarvestSQL("mysql", []string{""}); err == nil || !strings.Contains(err.Error(), "empty schema") {
		t.Errorf("mysql empty schema err = %v", err)
	}
	if _, err := HarvestSQL("nope", nil); err == nil || !strings.Contains(err.Error(), "unknown dialect") {
		t.Errorf("unknown dialect err = %v", err)
	}
	if _, err := HarvestSQL("postgresql", []string{"bad\x00name"}); err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Errorf("NUL schema err = %v", err)
	}
}

func TestParseHarvestFixture(t *testing.T) {
	src, err := os.ReadFile("../testdata/harvest/pg.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseHarvest(src, "")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || s.Names[0].Name != "public" {
		t.Fatalf("schema = %+v", s)
	}
	if len(s.Names[0].Tables) != 3 {
		t.Fatalf("tables = %+v", s.Names[0].Tables)
	}
	users := s.Names[0].Tables[0]
	if users.Name != "users" || len(users.Columns) != 6 {
		t.Fatalf("users = %+v", users)
	}
	if got := users.Columns[2]; got.Name != "display_name" || got.SQLType != "varchar(120)" || !got.Nullable {
		t.Errorf("display_name = %+v", got)
	}
	if len(users.PrimaryKey) != 1 || users.PrimaryKey[0] != "id" {
		t.Errorf("primary key = %v", users.PrimaryKey)
	}
	assertGeneratesGolden(t, s)
}

// TestParseHarvestLivePostgres16Fixture is the L1 contract fixture: it was
// captured verbatim from `squill-gen harvest | psql -At` against PostgreSQL
// 16.16, so it pins the real output types ("character varying(120)",
// "timestamp with time zone") rather than the hand-written fixture's spelling.
func TestParseHarvestLivePostgres16Fixture(t *testing.T) {
	src, err := os.ReadFile("../testdata/harvest/pg_live16.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseHarvest(src, "")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || len(s.Names[0].Tables) != 3 {
		t.Fatalf("schema = %+v", s)
	}
	assertGeneratesGolden(t, s)
}

func assertGeneratesGolden(t *testing.T, s Schema) {
	t.Helper()
	tm, err := LoadTypeMap("../catalog/codegen/postgresql.json")
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := Generate(s, Config{Dialect: "postgresql", Package: "dbschema", TypeMap: tm})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["schema.go"], want) {
		t.Errorf("harvest pipeline differs from golden.\n--- got ---\n%s\n--- want ---\n%s", files["schema.go"], want)
	}
}

func TestParseHarvestOrdersByPosition(t *testing.T) {
	src := []byte(`#squill-harvest/1
#dialect	postgresql
public	t	b	text	0	0	2
public	t	a	bigint	0	1	1
public	t	c	jsonb	1	0	3
`)
	s, err := ParseHarvest(src, "")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	cols := s.Names[0].Tables[0].Columns
	if len(cols) != 3 || cols[0].Name != "a" || cols[1].Name != "b" || cols[2].Name != "c" {
		t.Fatalf("columns = %+v", cols)
	}
	if pk := s.Names[0].Tables[0].PrimaryKey; len(pk) != 1 || pk[0] != "a" {
		t.Errorf("primary key = %v", pk)
	}
}

func TestParseHarvestErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		pass string
		want string
	}{
		{"no rows", "#squill-harvest/1\n", "", "no rows"},
		{"missing dialect", "public\tt\tc\tint\t0\t0\t1\n", "", "no #dialect header"},
		{"dialect conflict", "#dialect\tmysql\npublic\tt\tc\tint\t0\t0\t1\n", "postgresql", "does not match"},
		{"field count", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t0\n", "", "expected 7"},
		{"bad nullable", "#dialect\tpostgresql\npublic\tt\tc\tint\tyes\t0\t1\n", "", "nullable"},
		{"bad pk", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t2\t1\n", "", "primary_key"},
		{"bad position", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t0\tx\n", "", "position"},
		{"zero position", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t0\t0\n", "", "position"},
		{"duplicate position", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t0\t1\npublic\tt\td\tint\t0\t0\t1\n", "", "duplicate position"},
		{"duplicate column", "#dialect\tpostgresql\npublic\tt\tc\tint\t0\t0\t1\npublic\tt\tc\tint\t0\t0\t2\n", "", "duplicate column"},
		{"empty identifier", "#dialect\tpostgresql\npublic\t\tc\tint\t0\t0\t1\n", "", "empty namespace"},
		{"missing type", "#dialect\tpostgresql\npublic\tt\tc\t\t0\t0\t1\n", "", "missing type"},
		{"nul identifier", "#dialect\tpostgresql\npublic\tt\tc\x00\tint\t0\t0\t1\n", "", "NUL"},
	}
	for _, c := range cases {
		_, err := ParseHarvest([]byte(c.src), c.pass)
		if err == nil {
			t.Errorf("%s: expected error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %q, want %q", c.name, err, c.want)
		}
	}
}

func TestParseSchemaDocumentDispatch(t *testing.T) {
	// JSON document.
	jsonSrc, err := os.ReadFile("../testdata/codegen/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSchemaDocument(jsonSrc, "postgresql")
	if err != nil || s.Dialect != "postgresql" {
		t.Fatalf("json dispatch = %+v, %v", s, err)
	}
	if _, err := ParseSchemaDocument(jsonSrc, "mysql"); err == nil {
		t.Error("expected dialect mismatch for JSON document")
	}

	// Harvest TSV.
	tsvSrc, err := os.ReadFile("../testdata/harvest/pg.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err = ParseSchemaDocument(tsvSrc, "")
	if err != nil || len(s.Names) != 1 {
		t.Fatalf("tsv dispatch = %+v, %v", s, err)
	}
}

func TestHarvestSQLMySQL(t *testing.T) {
	q, err := HarvestSQL("mysql", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"#squill-harvest/1",
		"'#dialect', char(9), 'mysql'",
		"information_schema.columns",
		"c.column_type",
		"c.table_schema = DATABASE()",
		"concat_ws(char(9)",
		"constraint_name = 'PRIMARY'",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("mysql harvest missing %q:\n%s", want, q)
		}
	}

	q, err = HarvestSQL("mysql", []string{"o'brien", "app"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, `c.table_schema IN ('o''brien', 'app')`) {
		t.Errorf("mysql schema filter not escaped:\n%s", q)
	}

	q, err = HarvestSQL("mysql", []string{"*"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "NOT IN ('mysql', 'information_schema', 'performance_schema', 'sys')") {
		t.Errorf("mysql star filter missing system databases:\n%s", q)
	}
}

func TestHarvestSQLSQLite(t *testing.T) {
	q, err := HarvestSQL("sqlite", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"#squill-harvest/1",
		"'sqlite'",
		"sqlite_master",
		"pragma_table_info",
		"THEN 'any'",
		"p.cid + 1",
	} {
		if !strings.Contains(q, want) {
			t.Errorf("sqlite harvest missing %q:\n%s", want, q)
		}
	}
	if _, err := HarvestSQL("sqlite", []string{"other"}); err == nil || !strings.Contains(err.Error(), "main") {
		t.Errorf("sqlite schema err = %v", err)
	}
	if _, err := HarvestSQL("sqlite", []string{"main", "*"}); err != nil {
		t.Errorf("sqlite main/* should be accepted: %v", err)
	}
}

func TestHarvestSQLOracle(t *testing.T) {
	for _, dialect := range []string{"oracle12", "oracle11"} {
		q, err := HarvestSQL(dialect, nil)
		if err != nil {
			t.Fatalf("%s: %v", dialect, err)
		}
		for _, want := range []string{
			"#squill-harvest/1",
			"all_tab_columns",
			"all_constraints",
			"NUMBER(",
			"chr(9)",
			"SYS_CONTEXT('USERENV', 'CURRENT_SCHEMA')",
			"'" + dialect + "'",
		} {
			if !strings.Contains(q, want) {
				t.Errorf("%s harvest missing %q:\n%s", dialect, want, q)
			}
		}
	}

	q, err := HarvestSQL("oracle12", []string{"app"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "t.owner IN ('APP')") {
		t.Errorf("oracle schema should fold to upper case:\n%s", q)
	}

	q, err = HarvestSQL("oracle12", []string{"*"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "NOT IN ('SYS', 'SYSTEM'") {
		t.Errorf("oracle star filter missing system schemas:\n%s", q)
	}
}

func TestGeneratePerDialectFixtures(t *testing.T) {
	cases := []struct {
		file    string
		dialect string
		want    []string
	}{
		{
			file: "../testdata/harvest/sqlite.tsv", dialect: "sqlite",
			want: []string{
				`NewField[int64](People, "id")`,
				`NewField[*string](People, "nickname")`,
				`NewField[[]byte](People, "payload")`,
				`NewField[*float64](People, "score")`,
				"var People = squill.NewTable(\"people\")",
			},
		},
		{
			file: "../testdata/harvest/mysql.tsv", dialect: "mysql",
			want: []string{
				`NewField[uint64](Users, "id")`,
				`NewField[string](Users, "email")`,
				`NewField[*uint8](Users, "age")`,
				`NewField[string](Users, "role")`,
				`NewField[json.RawMessage](Users, "meta")`,
				`NewField[time.Time](Users, "created_at")`,
			},
		},
		{
			file: "../testdata/harvest/oracle12.tsv", dialect: "oracle12",
			want: []string{
				`NewField[string](Users, "ID")`,
				`NewField[string](Users, "EMAIL")`,
				`NewField[time.Time](Users, "CREATED_AT")`,
				`NewField[*string](Users, "NOTES")`,
				`NewField[[]byte](Docs, "BODY")`,
			},
		},
		{
			file: "../testdata/harvest/oracle11.tsv", dialect: "oracle11",
			want: []string{
				`NewField[time.Time](Users, "CREATED_AT")`,
				`NewField[*string](Users, "NOTES")`,
			},
		},
	}
	for _, c := range cases {
		src, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		s, err := ParseHarvest(src, c.dialect)
		if err != nil {
			t.Fatalf("%s: %v", c.file, err)
		}
		tm, err := LoadTypeMap("../catalog/codegen/" + c.dialect + ".json")
		if err != nil {
			t.Fatalf("%s: %v", c.dialect, err)
		}
		cfg := Config{Dialect: c.dialect, Package: "dbschema", TypeMap: tm}
		files, warnings, err := Generate(s, cfg)
		if err != nil {
			t.Fatalf("%s: Generate: %v", c.file, err)
		}
		if len(warnings) != 0 {
			t.Errorf("%s: warnings = %v", c.file, warnings)
		}
		out := string(files["schema.go"])
		for _, want := range c.want {
			if !strings.Contains(out, want) {
				t.Errorf("%s: missing %q in:\n%s", c.file, want, out)
			}
		}
		again, _, err := Generate(s, cfg)
		if err != nil || !bytes.Equal(files["schema.go"], again["schema.go"]) {
			t.Errorf("%s: output not deterministic", c.file)
		}
	}
}

// TestLiveFixturesMatchHandwrittenFixtures pins the real client output captured
// from sqlite3 and mysql: each live TSV must generate exactly what the
// hand-written fixture generates, so parser/type-mapping changes cannot drift.
func TestLiveFixturesMatchHandwrittenFixtures(t *testing.T) {
	cases := []struct{ dialect, live, handwritten string }{
		{"sqlite", "../testdata/harvest/sqlite_live.tsv", "../testdata/harvest/sqlite.tsv"},
		{"mysql", "../testdata/harvest/mysql_live.tsv", "../testdata/harvest/mysql.tsv"},
	}
	for _, c := range cases {
		tm, err := LoadTypeMap("../catalog/codegen/" + c.dialect + ".json")
		if err != nil {
			t.Fatalf("%s: %v", c.dialect, err)
		}
		cfg := Config{Dialect: c.dialect, Package: "dbschema", TypeMap: tm}
		live, err := os.ReadFile(c.live)
		if err != nil {
			t.Fatalf("%s: %v", c.live, err)
		}
		hand, err := os.ReadFile(c.handwritten)
		if err != nil {
			t.Fatalf("%s: %v", c.handwritten, err)
		}
		liveSchema, err := ParseHarvest(live, c.dialect)
		if err != nil {
			t.Fatalf("%s: %v", c.live, err)
		}
		handSchema, err := ParseHarvest(hand, c.dialect)
		if err != nil {
			t.Fatalf("%s: %v", c.handwritten, err)
		}
		liveFiles, _, err := Generate(liveSchema, cfg)
		if err != nil {
			t.Fatalf("%s: Generate: %v", c.dialect, err)
		}
		handFiles, _, err := Generate(handSchema, cfg)
		if err != nil {
			t.Fatalf("%s: Generate: %v", c.dialect, err)
		}
		if !bytes.Equal(liveFiles["schema.go"], handFiles["schema.go"]) {
			t.Errorf("%s: live and hand-written fixtures generate different code", c.dialect)
		}
	}
}

// TestParseHarvestOracleLiveFixture pins a real 26ai/23ai output sample
// (SYS.OBJ$ captured through sqlplus) and checks the Oracle type spellings the
// live catalog returns: NUMBER, VARCHAR2(n), DATE and RAW(n).
func TestParseHarvestOracleLiveFixture(t *testing.T) {
	src, err := os.ReadFile("../testdata/harvest/oracle12_live.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseHarvest(src, "")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	if s.Dialect != "oracle12" || len(s.Names) != 1 || s.Names[0].Name != "SYS" {
		t.Fatalf("schema = %+v", s)
	}
	tm, err := LoadTypeMap("../catalog/codegen/oracle12.json")
	if err != nil {
		t.Fatal(err)
	}
	files, warnings, err := Generate(s, Config{Dialect: "oracle12", Package: "dbschema", TypeMap: tm})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(warnings) != 0 {
		t.Errorf("warnings = %v", warnings)
	}
	out := string(files["schema.go"])
	for _, want := range []string{
		`var Obj = squill.NewTable("OBJ$")`,
		`NewField[string](Obj, "NAME")`,
		`NewField[time.Time](Obj, "CTIME")`,
		`NewField[[]byte](Obj, "OID$")`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("live Oracle output missing %q:\n%s", want, out)
		}
	}
}

// TestParseHarvestOracle11LiveFixture pins a real Oracle 11g capture
// (SYS.USER$ and SYS.ALERT_QT via sqlplus), including DATE -> time.Time,
// NUMBER -> string and the one PK-bearing table.
func TestParseHarvestOracle11LiveFixture(t *testing.T) {
	src, err := os.ReadFile("../testdata/harvest/oracle11_live.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseHarvest(src, "")
	if err != nil {
		t.Fatalf("ParseHarvest: %v", err)
	}
	if s.Dialect != "oracle11" || len(s.Names) != 1 || s.Names[0].Name != "SYS" {
		t.Fatalf("schema = %+v", s)
	}
	var alertQT *Table
	for i := range s.Names[0].Tables {
		if s.Names[0].Tables[i].Name == "ALERT_QT" {
			alertQT = &s.Names[0].Tables[i]
		}
	}
	if alertQT == nil {
		t.Fatalf("ALERT_QT missing: %+v", s.Names[0].Tables)
	}
	if len(alertQT.PrimaryKey) != 1 || alertQT.PrimaryKey[0] != "MSGID" {
		t.Errorf("ALERT_QT primary key = %v, want [MSGID]", alertQT.PrimaryKey)
	}

	tm, err := LoadTypeMap("../catalog/codegen/oracle11.json")
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := Generate(s, Config{Dialect: "oracle11", Package: "dbschema", TypeMap: tm})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	out := string(files["schema.go"])
	for _, want := range []string{
		`var User = squill.NewTable("USER$")`,
		`NewField[time.Time](User, "CTIME")`,
		`NewField[string](User, "USER#")`,
		`var AlertQt = squill.NewTable("ALERT_QT")`,
		`NewField[[]byte](AlertQt, "MSGID")`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("live Oracle 11g output missing %q:\n%s", want, out)
		}
	}
}
