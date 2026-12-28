package gen

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestParseDDLMatchesJSONPipeline(t *testing.T) {
	src, err := os.ReadFile("../testdata/ddl/pg/schema.sql")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ParseDDL(src, "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || s.Names[0].Name != "public" {
		t.Fatalf("schema = %+v", s)
	}
	if got := len(s.Names[0].Tables); got != 3 {
		t.Fatalf("tables = %d, want 3", got)
	}

	tm, err := LoadTypeMap("../catalog/codegen/postgresql.json")
	if err != nil {
		t.Fatal(err)
	}
	files, warnings, err := Generate(s, Config{Dialect: "postgresql", Package: "dbschema", TypeMap: tm})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"ltree"`) {
		t.Fatalf("warnings = %v", warnings)
	}
	want, err := os.ReadFile(goldenPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(files["schema.go"], want) {
		t.Errorf("DDL pipeline output differs from the JSON pipeline golden.\n--- ddl ---\n%s\n--- json ---\n%s", files["schema.go"], want)
	}
}

func TestParseDDLNullability(t *testing.T) {
	s, err := ParseDDL([]byte(`CREATE TABLE t (
		id     bigint GENERATED ALWAYS AS IDENTITY,
		email  text   NOT NULL,
		nick   text,
		doc_id bigint REFERENCES docs (id),
		CONSTRAINT t_pkey PRIMARY KEY (id)
	);`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	cols := s.Names[0].Tables[0].Columns
	want := []bool{false, false, true, true}
	for i, c := range cols {
		if c.Nullable != want[i] {
			t.Errorf("%s nullable = %v, want %v", c.Name, c.Nullable, want[i])
		}
	}
	if !cols[0].Identity {
		t.Error("id identity = false")
	}
	if got := s.Names[0].Tables[0].ForeignKeys; len(got) != 1 || got[0].RefTable != "docs" || got[0].RefColumns[0] != "id" {
		t.Errorf("foreign keys = %+v", got)
	}
}

func TestParseDDLAlterAddColumn(t *testing.T) {
	s, err := ParseDDL([]byte(`CREATE TABLE t (c int); ALTER TABLE t ADD COLUMN d text NOT NULL;`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	cols := s.Names[0].Tables[0].Columns
	if len(cols) != 2 || cols[1].Name != "d" || cols[1].SQLType != "text" || cols[1].Nullable {
		t.Fatalf("columns = %+v", cols)
	}
}

func TestParseDDLQuotedIdentifiers(t *testing.T) {
	s, err := ParseDDL([]byte(`CREATE TABLE "Users" ("ID" bigint);`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if got := s.Names[0].Tables[0].Name; got != "Users" {
		t.Errorf("table = %q, want Users (quoted identifiers are preserved)", got)
	}
	if got := s.Names[0].Tables[0].Columns[0].Name; got != "ID" {
		t.Errorf("column = %q, want ID", got)
	}
}

func TestParseDDLTypesAndDefaults(t *testing.T) {
	s, err := ParseDDL([]byte(`CREATE TABLE t (
		a varchar ( 120 ),
		b timestamp ( 6 ) with time zone,
		c int DEFAULT NULL,
		d timestamptz DEFAULT now(),
		e text[] 
	);`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	cols := s.Names[0].Tables[0].Columns
	if cols[4].SQLType != "text[]" {
		t.Errorf("text[] type = %q", cols[4].SQLType)
	}
	if cols[2].Default == "" || cols[3].Default != "now()" {
		t.Errorf("defaults = %q / %q", cols[2].Default, cols[3].Default)
	}
	tm, err := LoadTypeMap("../catalog/codegen/postgresql.json")
	if err != nil {
		t.Fatal(err)
	}
	files, _, err := Generate(s, Config{Dialect: "postgresql", Package: "p", TypeMap: tm})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	src := string(files["schema.go"])
	for _, want := range []string{
		`NewField[*string](T, "a")`,
		`NewField[*time.Time](T, "b")`,
		`NewField[*int32](T, "c")`,
		`NewField[[]string](T, "e")`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q in:\n%s", want, src)
		}
	}
}

func TestParseDDLAllowlistedStatements(t *testing.T) {
	s, err := ParseDDL([]byte(`
		CREATE EXTENSION IF NOT EXISTS pgcrypto;
		CREATE SEQUENCE s START 1;
		CREATE INDEX i ON t (c);
		CREATE UNIQUE INDEX u ON t (d);
		COMMENT ON COLUMN t.c IS 'x';
		GRANT SELECT ON t TO app;
		REVOKE ALL ON t FROM app;
		SET search_path TO public;
		DROP TABLE IF EXISTS old, older CASCADE;
		CREATE SCHEMA IF NOT EXISTS audit;
		CREATE TABLE t (c int);
	`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if len(s.Names) != 1 || len(s.Names[0].Tables) != 1 {
		t.Fatalf("schema = %+v", s)
	}
}

func TestParseDDLComments(t *testing.T) {
	s, err := ParseDDL([]byte(`
		-- line comment
		/* block /* nested */ still block */
		CREATE TABLE t (
			c text DEFAULT 'a''b' -- trailing
		);
	`), "postgresql")
	if err != nil {
		t.Fatalf("ParseDDL: %v", err)
	}
	if got := s.Names[0].Tables[0].Columns[0].Default; got != "'a''b'" {
		t.Errorf("default = %q", got)
	}
}

func TestParseDDLErrors(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want string
	}{
		{"unsupported create type", `CREATE TYPE mood AS ENUM ('a');`, "unsupported DDL statement CREATE TYPE"},
		{"temporary table", `CREATE TEMPORARY TABLE t (c int);`, "unsupported DDL statement CREATE TEMPORARY"},
		{"create table as", `CREATE TABLE t AS SELECT 1;`, "AS is not supported"},
		{"generated stored", `CREATE TABLE t (c int GENERATED ALWAYS AS (1) STORED);`, "generated columns are not supported"},
		{"partitioned", `CREATE TABLE t (c int) PARTITION BY LIST (c);`, "unsupported table option"},
		{"inherits", `CREATE TABLE t (c int) INHERITS (u);`, "unsupported table option"},
		{"duplicate table", `CREATE TABLE t (c int); CREATE TABLE t (d int);`, "duplicate table"},
		{"duplicate primary key", `CREATE TABLE t (a int PRIMARY KEY, b int PRIMARY KEY);`, "duplicate primary key"},
		{"unterminated table", `CREATE TABLE t (`, "unexpected end of input"},
		{"missing type", `CREATE TABLE t (NOT NULL);`, "missing type"},
		{"missing default expr", `CREATE TABLE t (c int DEFAULT );`, "missing DEFAULT expression"},
		{"missing close paren", `CREATE TABLE t (c int`, "expected ',' or ')'"},
		{"empty table", `CREATE TABLE t ();`, "no columns"},
		{"unknown alter action", `CREATE TABLE t (c int); ALTER TABLE t TRUNCATE COLUMN c;`, "unsupported ALTER TABLE"},
		{"unknown alter table", `ALTER TABLE nope ADD COLUMN c int;`, "unknown table"},
		{"unknown drop", `DROP VIEW v;`, "unsupported DDL statement DROP VIEW"},
		{"unknown statement", `INSERT INTO t VALUES (1);`, "unsupported DDL statement"},
		{"unterminated string", `CREATE TABLE t (c text DEFAULT 'x);`, "unterminated string literal"},
		{"unterminated comment", `/* nope`, "unterminated block comment"},
		{"pk unknown column", `CREATE TABLE t (c int, PRIMARY KEY (id));`, "unknown column"},
		{"unbalanced check", `CREATE TABLE t (c int, CHECK (c > 0);`, "expected ',' or ')'"},
		{"no tables", `CREATE INDEX i ON t (c);`, "no CREATE TABLE statements"},
	}
	for _, c := range cases {
		_, err := ParseDDL([]byte(c.src), "postgresql")
		if err == nil {
			t.Errorf("%s: expected error", c.name)
			continue
		}
		if !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %q, want %q", c.name, err, c.want)
		}
	}
}

func TestParseDDLPositions(t *testing.T) {
	_, err := ParseDDL([]byte("CREATE TABLE t (\n  c int GENERATED ALWAYS AS (1) STORED\n);"), "postgresql")
	if err == nil || !strings.HasPrefix(err.Error(), "2:") || !strings.Contains(err.Error(), "generated columns are not supported") {
		t.Fatalf("err = %v, want a 2:<col> position and the generated-column message", err)
	}
}

func TestParseDDLUnknownDialect(t *testing.T) {
	if _, err := ParseDDL([]byte(`CREATE TABLE t (c int);`), "nope"); err == nil || !strings.Contains(err.Error(), "unknown dialect") {
		t.Fatalf("err = %v", err)
	}
}

func TestMergeSchemas(t *testing.T) {
	a, err := ParseDDL([]byte(`CREATE TABLE a (x int);`), "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseDDL([]byte(`CREATE TABLE b (y int);`), "postgresql")
	if err != nil {
		t.Fatal(err)
	}
	merged, err := MergeSchemas(a, b)
	if err != nil {
		t.Fatalf("MergeSchemas: %v", err)
	}
	if len(merged.Names) != 1 || len(merged.Names[0].Tables) != 2 {
		t.Fatalf("merged = %+v", merged)
	}
	if _, err := MergeSchemas(merged, b); err == nil || !strings.Contains(err.Error(), "duplicate table") {
		t.Errorf("duplicate merge err = %v", err)
	}
	other := Schema{Dialect: "mysql", Names: []Namespace{{Name: "x", Tables: []Table{{Name: "t", Columns: []Column{{Name: "c", SQLType: "int"}}}}}}}
	if _, err := MergeSchemas(a, other); err == nil || !strings.Contains(err.Error(), "cannot merge") {
		t.Errorf("dialect merge err = %v", err)
	}
}

func TestParseDDLMatchesHarvestPerDialect(t *testing.T) {
	cases := []struct{ dialect, ddl, tsv string }{
		{"mysql", "../testdata/ddl/mysql/schema.sql", "../testdata/harvest/mysql.tsv"},
		{"sqlite", "../testdata/ddl/sqlite/schema.sql", "../testdata/harvest/sqlite.tsv"},
		{"oracle12", "../testdata/ddl/oracle12/schema.sql", "../testdata/harvest/oracle12.tsv"},
		{"oracle11", "../testdata/ddl/oracle11/schema.sql", "../testdata/harvest/oracle11.tsv"},
	}
	for _, c := range cases {
		ddlSrc, err := os.ReadFile(c.ddl)
		if err != nil {
			t.Fatalf("%s: %v", c.ddl, err)
		}
		tsvSrc, err := os.ReadFile(c.tsv)
		if err != nil {
			t.Fatalf("%s: %v", c.tsv, err)
		}
		ddlSchema, err := ParseDDL(ddlSrc, c.dialect)
		if err != nil {
			t.Fatalf("%s: ParseDDL: %v", c.ddl, err)
		}
		tsvSchema, err := ParseHarvest(tsvSrc, c.dialect)
		if err != nil {
			t.Fatalf("%s: ParseHarvest: %v", c.tsv, err)
		}
		tm, err := LoadTypeMap("../catalog/codegen/" + c.dialect + ".json")
		if err != nil {
			t.Fatalf("%s: %v", c.dialect, err)
		}
		cfg := Config{Dialect: c.dialect, Package: "dbschema", TypeMap: tm}
		ddlFiles, ddlWarn, err := Generate(ddlSchema, cfg)
		if err != nil {
			t.Fatalf("%s: Generate(ddl): %v", c.ddl, err)
		}
		tsvFiles, tsvWarn, err := Generate(tsvSchema, cfg)
		if err != nil {
			t.Fatalf("%s: Generate(tsv): %v", c.tsv, err)
		}
		if !bytes.Equal(ddlFiles["schema.go"], tsvFiles["schema.go"]) {
			t.Errorf("%s: DDL and harvest generate different code\n--- ddl ---\n%s\n--- tsv ---\n%s",
				c.dialect, ddlFiles["schema.go"], tsvFiles["schema.go"])
		}
		if len(ddlWarn) != len(tsvWarn) {
			t.Errorf("%s: warnings differ: ddl=%v tsv=%v", c.dialect, ddlWarn, tsvWarn)
		}
	}
}
