package gen

import (
	"context"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/internal/fakedriver"
)

func TestHarvestSQLRejectsUnsafeSchemaNames(t *testing.T) {
	cases := []struct {
		dialect string
		schema  string
		want    string
	}{
		{"postgresql", "public\nDROP TABLE x; --", "control character"},
		{"postgresql", `pub\lic`, "backslash"},
		{"mysql", `pub\lic`, "backslash"},
		{"mysql", "püblic", "ASCII"},
		{"oracle12", "app\n", "control character"},
	}
	for _, c := range cases {
		_, err := HarvestSQL(c.dialect, []string{c.schema})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s %q: err = %v, want %q", c.dialect, c.schema, err, c.want)
		}
	}

	// Quotes are still doubled, and names never appear in the comment header.
	q, err := HarvestSQL("postgresql", []string{"o'brien"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "'o''brien'") {
		t.Errorf("quote not doubled:\n%s", q)
	}
	header := strings.SplitN(q, "\n", 2)[0]
	if strings.Contains(header, "brien") {
		t.Errorf("schema name leaked into the SQL comment header: %q", header)
	}
	if strings.Contains(q, "\nDROP") {
		t.Errorf("newline injected into harvest SQL:\n%s", q)
	}
}

func TestTagLiteralRoundTrip(t *testing.T) {
	for _, col := range []string{`plain`, `a"b`, `a,b`, `a\b`, "a`b", "a\nb"} {
		tag := tagLiteral("db:" + strconv.Quote(col))
		text, err := strconv.Unquote(tag)
		if err != nil {
			t.Fatalf("column %q: tag %s is not a Go string literal: %v", col, tag, err)
		}
		if got := reflect.StructTag(text).Get("db"); got != col {
			t.Errorf("column %q: tag round-trips to %q (tag text %q)", col, got, text)
		}
	}
}

func TestParseTypeMapRejectsGoInjection(t *testing.T) {
	bad := []string{
		`string; func init() {}`,
		`func()`,
		`map[string]string`,
		"int64 `x`",
		`time.Time; import "os"`,
	}
	for _, goType := range bad {
		src := fmt.Sprintf(`{"dialect":"postgresql","types":[{"sql":"a","go":%q}]}`, goType)
		if _, err := ParseTypeMap([]byte(src)); err == nil {
			t.Errorf("go type %q was accepted", goType)
		}
	}
	good := []string{`int64`, `*string`, `[]byte`, `time.Time`, `json.RawMessage`, `sql.Null[int64]`, `[][]string`}
	for _, goType := range good {
		src := fmt.Sprintf(`{"dialect":"postgresql","types":[{"sql":"a","go":%q}]}`, goType)
		if _, err := ParseTypeMap([]byte(src)); err != nil {
			t.Errorf("go type %q rejected: %v", goType, err)
		}
	}
}

func TestGoNameFiltersCombiningMarks(t *testing.T) {
	if got := goName("İstanbul"); got != "Istanbul" {
		t.Errorf(`goName("İstanbul") = %q, want "Istanbul"`, got)
	}
}

func TestValidPackageRejectsReserved(t *testing.T) {
	base := Schema{Dialect: "postgresql", Names: []Namespace{{Name: "public", Tables: []Table{{
		Name: "t", Columns: []Column{{Name: "c", SQLType: "bigint"}},
	}}}}}
	tm := mustTypeMap(t)
	for _, pkg := range []string{"_", "time", "sql", "json", "squill"} {
		if _, _, err := Generate(base, Config{Dialect: "postgresql", Package: pkg, TypeMap: tm}); err == nil ||
			!strings.Contains(err.Error(), "package name") {
			t.Errorf("package %q: err = %v", pkg, err)
		}
	}
}

func mustTypeMap(t *testing.T) *TypeMap {
	t.Helper()
	tm, err := ParseTypeMap([]byte(`{"dialect":"postgresql","types":[{"sql":"bigint","go":"int64"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	return tm
}

func TestWriteFilesOwnershipAndStaleRows(t *testing.T) {
	files := map[string][]byte{"schema.go": []byte(GeneratedHeader + "\n\npackage p\n")}
	dir := t.TempDir()
	if err := WriteFiles(dir, files); err != nil {
		t.Fatalf("first write: %v", err)
	}
	if err := WriteFiles(dir, files); err != nil {
		t.Fatalf("overwrite generated: %v", err)
	}

	// Refuses to clobber hand-written files.
	handDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(handDir, "schema.go"), []byte("package hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(handDir, files); err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("hand-written overwrite err = %v", err)
	}

	// Removes a stale generated rows.go when rows are no longer emitted.
	staleDir := t.TempDir()
	if err := WriteFiles(staleDir, map[string][]byte{
		"schema.go": files["schema.go"],
		"rows.go":   []byte(GeneratedHeader + "\n\npackage p\n"),
	}); err != nil {
		t.Fatal(err)
	}
	if err := WriteFiles(staleDir, files); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(staleDir, "rows.go")); !os.IsNotExist(err) {
		t.Errorf("stale rows.go was not removed: %v", err)
	}

	if err := WriteFiles(t.TempDir(), map[string][]byte{"../escape.go": files["schema.go"]}); err == nil {
		t.Error("path traversal in a generated name was accepted")
	}
}

func TestIntrospectOracleUsesTransaction(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const dsn = "fake-oracle-tx"
	rec := fakedriver.Set(dsn, func(query string) ([]string, [][]driver.Value, error) {
		switch {
		case strings.HasPrefix(query, "SET TRANSACTION"):
			return nil, nil, nil
		case strings.Contains(query, "#squill-harvest/1"):
			return []string{"row"}, [][]driver.Value{
				{"#dialect\toracle12"},
				{"APP\tUSERS\tID\tNUMBER(10,0)\t0\t1\t1"},
			}, nil
		}
		return nil, nil, fmt.Errorf("unexpected query: %s", query)
	})
	t.Setenv("SQUILL_ORACLE_DSN", dsn)
	s, err := Introspect(context.Background(), Config{
		Dialect: "oracle12", Driver: fakedriver.DriverName, DSN: "env:SQUILL_ORACLE_DSN",
	})
	if err != nil {
		t.Fatalf("Introspect: %v", err)
	}
	if len(s.Names) != 1 || s.Names[0].Tables[0].Name != "USERS" {
		t.Fatalf("schema = %+v", s)
	}
	queries := rec.Queries()
	if len(queries) < 2 || !strings.HasPrefix(queries[0], "SET TRANSACTION READ ONLY") {
		t.Fatalf("queries = %v, want SET TRANSACTION first", queries)
	}
}

func TestRedactPasswordComponent(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const secret = "postgres://user:topsecret@localhost:5432/db"
	fakedriver.Set(secret, func(string) ([]string, [][]driver.Value, error) {
		return nil, nil, fmt.Errorf("auth failed for password topsecret")
	})
	t.Setenv("SQUILL_PW_DSN", secret)
	_, err := Introspect(context.Background(), Config{
		Dialect: "postgresql", Driver: fakedriver.DriverName, DSN: "env:SQUILL_PW_DSN",
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("password leaked: %v", err)
	}
}

func TestResolveDSNFileSingleLine(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dsn")
	if err := os.WriteFile(path, []byte("postgres://a\npostgres://b\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDSN("file:" + path); err == nil || !strings.Contains(err.Error(), "single line") {
		t.Fatalf("multi-line DSN err = %v", err)
	}
	if err := os.WriteFile(path, []byte("postgres://a\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveDSN("file:" + path); err != nil || got != "postgres://a" {
		t.Fatalf("single-line DSN = %q, %v", got, err)
	}
}
