package codegen

import (
	"bytes"
	"flag"
	"go/format"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "rewrite golden files")

const goldenPath = "../../testdata/codegen/golden/schema.go"
const goldenRowsPath = "../../testdata/codegen/golden/rows.go"

func baseConfig(t *testing.T) (Schema, Config) {
	t.Helper()
	data, err := os.ReadFile("../../testdata/codegen/schema.json")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseSchemaJSON(data)
	if err != nil {
		t.Fatal(err)
	}
	tm, err := LoadTypeMap("../../catalog/codegen/postgresql.json")
	if err != nil {
		t.Fatal(err)
	}
	return s, Config{
		Dialect:   "postgresql",
		Package:   "dbschema",
		NullStyle: NullStylePointer,
		TypeMap:   tm,
	}
}

func TestGenerateGolden(t *testing.T) {
	s, cfg := baseConfig(t)
	cfg.Rows = true
	files, warnings, err := Generate(s, cfg)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `unknown SQL type "ltree"`) {
		t.Fatalf("warnings = %v", warnings)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want schema.go and rows.go", keys(files))
	}
	for _, name := range []string{"schema.go", "rows.go"} {
		got, ok := files[name]
		if !ok {
			t.Fatalf("files = %v, missing %s", keys(files), name)
		}
		path := goldenPath
		if name == "rows.go" {
			path = goldenRowsPath
		}
		if *update {
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("golden: %v (run go test ./internal/codegen -update)", err)
		}
		if !bytes.Equal(got, want) {
			t.Errorf("generated %s differs from golden.\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
		}
	}
}

func TestGenerateDeterministic(t *testing.T) {
	s, cfg := baseConfig(t)
	first, _, err := Generate(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		next, _, err := Generate(s, cfg)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(first["schema.go"], next["schema.go"]) {
			t.Fatalf("output not deterministic on run %d", i+2)
		}
	}
	// go/format is idempotent, so a second pass must be a no-op.
	formatted, err := format.Source(first["schema.go"])
	if err != nil {
		t.Fatalf("generated source does not parse: %v", err)
	}
	if !bytes.Equal(formatted, first["schema.go"]) {
		t.Error("generated source is not gofmt-clean")
	}
}

func TestGenerateUnknownTypeStrict(t *testing.T) {
	s, cfg := baseConfig(t)
	cfg.Strict = true
	if _, _, err := Generate(s, cfg); err == nil || !strings.Contains(err.Error(), "unknown SQL type") {
		t.Fatalf("strict Generate() = %v, want unknown type error", err)
	}
}

func TestGenerateNullStyles(t *testing.T) {
	s := Schema{Dialect: "postgresql", Names: []Namespace{{
		Name: "public",
		Tables: []Table{{Name: "t", Columns: []Column{
			{Name: "n", SQLType: "bigint", Nullable: true},
			{Name: "names", SQLType: "text[]", Nullable: true},
		}}},
	}}}
	tm := mustParseTypeMap(t, testTypeMap)

	files, _, err := Generate(s, Config{Dialect: "postgresql", Package: "p", TypeMap: tm})
	if err != nil {
		t.Fatal(err)
	}
	src := string(files["schema.go"])
	if !strings.Contains(src, "NewField[*int64](T, \"n\")") {
		t.Errorf("pointer style missing *int64 in:\n%s", src)
	}
	if !strings.Contains(src, "NewField[[]string](T, \"names\")") {
		t.Errorf("slices must stay pointer-free in:\n%s", src)
	}

	files, _, err = Generate(s, Config{Dialect: "postgresql", Package: "p", NullStyle: NullStyleSQL, TypeMap: tm})
	if err != nil {
		t.Fatal(err)
	}
	src = string(files["schema.go"])
	if !strings.Contains(src, "NewField[sql.Null[int64]](T, \"n\")") {
		t.Errorf("sql style missing sql.Null in:\n%s", src)
	}
	if !strings.Contains(src, `"database/sql"`) {
		t.Errorf("sql style missing database/sql import in:\n%s", src)
	}
}

func TestGenerateCollision(t *testing.T) {
	s := Schema{Dialect: "postgresql", Names: []Namespace{{
		Name: "public",
		Tables: []Table{{Name: "t", Columns: []Column{
			{Name: "first_name", SQLType: "text"},
			{Name: "first__name", SQLType: "text"},
		}}},
	}}}
	_, _, err := Generate(s, Config{Dialect: "postgresql", Package: "p", TypeMap: mustParseTypeMap(t, testTypeMap)})
	if err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("Generate() = %v, want collision error", err)
	}
}

func TestGenerateQualifiers(t *testing.T) {
	twoNS := Schema{Dialect: "postgresql", Names: []Namespace{
		{Name: "public", Tables: []Table{{Name: "a", Columns: []Column{{Name: "id", SQLType: "bigint"}}}}},
		{Name: "audit", Tables: []Table{{Name: "b", Columns: []Column{{Name: "id", SQLType: "bigint"}}}}},
	}}
	tm := mustParseTypeMap(t, testTypeMap)
	files, _, err := Generate(twoNS, Config{Dialect: "postgresql", Package: "p", TypeMap: tm})
	if err != nil {
		t.Fatal(err)
	}
	src := string(files["schema.go"])
	for _, want := range []string{
		`var PublicA = squill.NewTable("a").InSchema("public")`,
		`var AuditB = squill.NewTable("b").InSchema("audit")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q in:\n%s", want, src)
		}
	}

	// Single non-default namespace on PostgreSQL keeps the qualifier...
	oneNS := Schema{Dialect: "postgresql", Names: []Namespace{
		{Name: "audit", Tables: []Table{{Name: "b", Columns: []Column{{Name: "id", SQLType: "bigint"}}}}},
	}}
	files, _, err = Generate(oneNS, Config{Dialect: "postgresql", Package: "p", TypeMap: tm})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["schema.go"]); !strings.Contains(src, ".InSchema(\"audit\")") {
		t.Errorf("missing InSchema for non-default namespace:\n%s", src)
	}

	// ...but MySQL never bakes in a database name when it is unambiguous.
	mysqlTM := mustParseTypeMap(t, `{"dialect":"mysql","types":[{"sql":"bigint","go":"int64"}]}`)
	mysqlSchema := oneNS
	mysqlSchema.Dialect = "mysql"
	files, _, err = Generate(mysqlSchema, Config{Dialect: "mysql", Package: "p", TypeMap: mysqlTM})
	if err != nil {
		t.Fatal(err)
	}
	if src := string(files["schema.go"]); strings.Contains(src, "InSchema") {
		t.Errorf("MySQL should omit InSchema:\n%s", src)
	}
}

func TestGenerateRejects(t *testing.T) {
	s, cfg := baseConfig(t)
	cases := []struct {
		name   string
		mutate func(*Config)
		want   string
	}{
		{"bad package", func(c *Config) { c.Package = "squill" }, "shadow"},
		{"empty package", func(c *Config) { c.Package = "" }, "package name"},
		{"nil map", func(c *Config) { c.TypeMap = nil }, "type map"},
		{"dialect mismatch", func(c *Config) { c.Dialect = "mysql" }, "dialect"},
		{"bad null style", func(c *Config) { c.NullStyle = "magic" }, "null style"},
		{"no match", func(c *Config) { c.Exclude = []string{"*"} }, "no tables matched"},
		{"bad row suffix", func(c *Config) { c.Rows = true; c.RowSuffix = "bad suffix" }, "row struct suffix"},
	}
	for _, c := range cases {
		_, _, err := Generate(s, func() Config { cc := cfg; c.mutate(&cc); return cc }())
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: Generate() = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestGenerateFilters(t *testing.T) {
	s, cfg := baseConfig(t)
	cfg.Tables = []string{"user_*"}
	files, _, err := Generate(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	src := string(files["schema.go"])
	if !strings.Contains(src, "UserEvents") || strings.Contains(src, "NewTable(\"users\")") || strings.Contains(src, "Documents") {
		t.Errorf("table filter not applied:\n%s", src)
	}
}

func keys(m map[string][]byte) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestGenerateRows(t *testing.T) {
	s, cfg := baseConfig(t)
	cfg.Rows = true
	files, _, err := Generate(s, cfg)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	rows := string(files["rows.go"])
	if strings.Contains(rows, "github.com/denisaditya0/squill") {
		t.Error("rows.go must not import squill")
	}
	for _, pattern := range []string{
		`(?m)^type UsersRow struct \{$`,
		`(?m)^\s+DisplayName \*string\s+` + "`db:\"display_name\"`" + `$`,
		`(?m)^\s+Path\s+Ltree\s+` + "`db:\"path\"`" + `$`,
		`(?m)^\s+Tags\s+\[\]string\s+` + "`db:\"tags\"`" + `$`,
		`(?m)^\s+UserID\s+int64\s+` + "`db:\"user_id\"`" + `$`,
		`(?m)^\s+Payload\s+json\.RawMessage\s+` + "`db:\"payload\"`" + `$`,
	} {
		if !regexp.MustCompile(pattern).MatchString(rows) {
			t.Errorf("rows.go missing %s:\n%s", pattern, rows)
		}
	}

	// sql null style uses sql.Null[T] and imports database/sql.
	cfg.NullStyle = NullStyleSQL
	files, _, err = Generate(s, cfg)
	if err != nil {
		t.Fatalf("Generate(sql): %v", err)
	}
	rows = string(files["rows.go"])
	if !regexp.MustCompile(`DisplayName\s+sql\.Null\[string\]`).MatchString(rows) {
		t.Errorf("sql style missing sql.Null[string]:\n%s", rows)
	}
	if !strings.Contains(rows, `"database/sql"`) {
		t.Errorf("sql style missing database/sql import:\n%s", rows)
	}

	// Custom suffix.
	cfg.NullStyle = NullStylePointer
	cfg.RowSuffix = "Record"
	files, _, err = Generate(s, cfg)
	if err != nil {
		t.Fatalf("Generate(suffix): %v", err)
	}
	if !strings.Contains(string(files["rows.go"]), "type UsersRecord struct {") {
		t.Errorf("custom suffix not applied:\n%s", files["rows.go"])
	}

	// A row struct name colliding with a table var is an error, not a rename.
	cfg = Config{Dialect: "postgresql", Package: "p", Rows: true, TypeMap: mustParseTypeMap(t, testTypeMap)}
	collide := Schema{Dialect: "postgresql", Names: []Namespace{{
		Name: "public",
		Tables: []Table{
			{Name: "users", Columns: []Column{{Name: "id", SQLType: "bigint"}}},
			{Name: "users_row", Columns: []Column{{Name: "id", SQLType: "bigint"}}},
		},
	}}}
	if _, _, err := Generate(collide, cfg); err == nil || !strings.Contains(err.Error(), "collides") {
		t.Fatalf("collision err = %v", err)
	}
}
