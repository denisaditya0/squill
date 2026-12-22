package codegen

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
	if _, err := HarvestSQL("mysql", nil); err == nil || !strings.Contains(err.Error(), "planned for 0.3.5") {
		t.Errorf("mysql err = %v", err)
	}
	if _, err := HarvestSQL("nope", nil); err == nil || !strings.Contains(err.Error(), "unknown dialect") {
		t.Errorf("unknown dialect err = %v", err)
	}
	if _, err := HarvestSQL("postgresql", []string{"bad\x00name"}); err == nil || !strings.Contains(err.Error(), "NUL") {
		t.Errorf("NUL schema err = %v", err)
	}
}

func TestParseHarvestFixture(t *testing.T) {
	src, err := os.ReadFile("../../testdata/harvest/pg.tsv")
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
	src, err := os.ReadFile("../../testdata/harvest/pg_live16.tsv")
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
	tm, err := LoadTypeMap("../../catalog/codegen/postgresql.json")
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
	jsonSrc, err := os.ReadFile("../../testdata/codegen/schema.json")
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
	tsvSrc, err := os.ReadFile("../../testdata/harvest/pg.tsv")
	if err != nil {
		t.Fatal(err)
	}
	s, err = ParseSchemaDocument(tsvSrc, "")
	if err != nil || len(s.Names) != 1 {
		t.Fatalf("tsv dispatch = %+v, %v", s, err)
	}
}
