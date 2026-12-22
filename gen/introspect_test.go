package gen_test

import (
	"context"
	"database/sql/driver"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/gen"
	"github.com/denisaditya0/squill/internal/fakedriver"
)

func harvestResponder(t *testing.T, rows []string) fakedriver.Responder {
	t.Helper()
	return func(query string) ([]string, [][]driver.Value, error) {
		if strings.HasPrefix(query, "SET SESSION CHARACTERISTICS") {
			return nil, nil, nil
		}
		if !strings.Contains(query, "#squill-harvest/1") {
			return nil, nil, fmt.Errorf("unexpected query: %s", query)
		}
		out := make([][]driver.Value, len(rows))
		for i, line := range rows {
			out[i] = []driver.Value{line}
		}
		return []string{"squill_harvest"}, out, nil
	}
}

func TestIntrospectThroughFakeDriver(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const dsn = "fake-pg-introspect"
	rec := fakedriver.Set(dsn, harvestResponder(t, []string{
		"#squill-harvest/1",
		"#dialect\tpostgresql",
		"public\tusers\tid\tbigint\t0\t1\t1",
		"public\tusers\temail\ttext\t1\t0\t2",
	}))
	t.Setenv("SQUILL_TEST_DSN", dsn)

	s, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql",
		Driver:  fakedriver.DriverName,
		DSN:     "env:SQUILL_TEST_DSN",
		Schema:  []string{"public"},
	})
	if err != nil {
		t.Fatalf("Introspect: %v", err)
	}
	if s.Dialect != "postgresql" || len(s.Names) != 1 || len(s.Names[0].Tables) != 1 {
		t.Fatalf("schema = %+v", s)
	}
	users := s.Names[0].Tables[0]
	if len(users.Columns) != 2 || users.Columns[1].Name != "email" || !users.Columns[1].Nullable {
		t.Errorf("columns = %+v", users.Columns)
	}
	queries := rec.Queries()
	if len(queries) != 2 {
		t.Fatalf("queries = %v, want read-only setup + harvest query", queries)
	}
	if !strings.HasPrefix(queries[0], "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY") {
		t.Errorf("first query = %q, want the read-only session", queries[0])
	}
	if !strings.Contains(queries[1], "pg_class") {
		t.Errorf("second query should be the harvest SQL: %q", queries[1])
	}
}

func TestRunWritesFilesAndWarnings(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const dsn = "fake-pg-run"
	fakedriver.Set(dsn, harvestResponder(t, []string{
		"#squill-harvest/1",
		"#dialect\tpostgresql",
		"public\tdocuments\tid\tbigserial\t0\t1\t1",
		"public\tdocuments\tpath\tltree\t0\t0\t2",
	}))
	t.Setenv("SQUILL_TEST_DSN", dsn)

	tm, err := gen.LoadTypeMap("../catalog/codegen/postgresql.json")
	if err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	var warnings []string
	err = gen.Run(context.Background(), gen.Config{
		Dialect: "postgresql",
		Package: "dbschema",
		Out:     out,
		Schema:  []string{"public"},
		Rows:    true,
		TypeMap: tm,
		Driver:  fakedriver.DriverName,
		DSN:     "env:SQUILL_TEST_DSN",
		Warnf: func(format string, args ...any) {
			warnings = append(warnings, fmt.Sprintf(format, args...))
		},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(warnings) != 1 || !strings.Contains(warnings[0], `"ltree"`) {
		t.Errorf("warnings = %v", warnings)
	}
	schemaSrc, err := os.ReadFile(filepath.Join(out, "schema.go"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(schemaSrc), `NewField[Ltree](Documents, "path")`) {
		t.Errorf("schema.go missing ltree alias:\n%s", schemaSrc)
	}
	if _, err := os.Stat(filepath.Join(out, "rows.go")); err != nil {
		t.Errorf("rows.go not written: %v", err)
	}
}

func TestIntrospectRejectsLiteralDSN(t *testing.T) {
	_, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql",
		Driver:  fakedriver.DriverName,
		DSN:     "postgres://user:topsecret@localhost/db",
	})
	if err == nil || !strings.Contains(err.Error(), "literal DSNs are rejected") {
		t.Fatalf("err = %v", err)
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Errorf("error leaked the DSN: %v", err)
	}
}

func TestIntrospectDSNForms(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const dsn = "fake-pg-file"
	fakedriver.Set(dsn, harvestResponder(t, []string{
		"#dialect\tpostgresql",
		"public\tt\tc\tint\t0\t0\t1",
	}))

	// env: unset and empty.
	t.Setenv("SQUILL_MISSING_DSN", "")
	if _, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql", Driver: fakedriver.DriverName, DSN: "env:SQUILL_MISSING_DSN",
	}); err == nil || !strings.Contains(err.Error(), "empty or unset") {
		t.Errorf("unset env err = %v", err)
	}

	// file: missing and valid.
	if _, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql", Driver: fakedriver.DriverName, DSN: "file:" + filepath.Join(t.TempDir(), "nope"),
	}); err == nil {
		t.Error("expected error for missing DSN file")
	}
	path := filepath.Join(t.TempDir(), "dsn")
	if err := os.WriteFile(path, []byte(dsn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql", Driver: fakedriver.DriverName, DSN: "file:" + path,
	})
	if err != nil {
		t.Fatalf("file DSN: %v", err)
	}
	if len(s.Names) != 1 || s.Names[0].Tables[0].Name != "t" {
		t.Errorf("schema = %+v", s)
	}
}

func TestIntrospectUnknownDriverHint(t *testing.T) {
	t.Setenv("SQUILL_SECRET_DSN", "postgres://user:topsecret@localhost/db")
	_, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql",
		Driver:  "definitely-not-linked",
		DSN:     "env:SQUILL_SECRET_DSN",
	})
	if err == nil || !strings.Contains(err.Error(), "not linked into this binary") {
		t.Fatalf("err = %v, want the linked-driver hint", err)
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Errorf("error leaked the DSN: %v", err)
	}
}

func TestIntrospectValidation(t *testing.T) {
	cases := []struct {
		name string
		cfg  gen.Config
		want string
	}{
		{"no driver", gen.Config{Dialect: "postgresql"}, "driver"},
		{"no dialect", gen.Config{Driver: "x"}, "dialect"},
		{"unknown dialect", gen.Config{Dialect: "nope", Driver: "x", DSN: "env:NONE"}, "unknown dialect"},
	}
	for _, c := range cases {
		_, err := gen.Introspect(context.Background(), c.cfg)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.want)
		}
	}
}

func TestRunRequiresOut(t *testing.T) {
	err := gen.Run(context.Background(), gen.Config{Dialect: "postgresql", Driver: "x"})
	if err == nil || !strings.Contains(err.Error(), "output directory") {
		t.Fatalf("err = %v", err)
	}
}

func TestIntrospectRedactsDSNFromDriverErrors(t *testing.T) {
	fakedriver.Clear()
	t.Cleanup(fakedriver.Clear)
	const secret = "postgres://user:topsecret@localhost:5432/db?sslmode=disable"
	fakedriver.Set(secret, func(string) ([]string, [][]driver.Value, error) {
		return nil, nil, fmt.Errorf("cannot connect using %s", secret)
	})
	t.Setenv("SQUILL_REDACT_DSN", secret)

	_, err := gen.Introspect(context.Background(), gen.Config{
		Dialect: "postgresql",
		Driver:  fakedriver.DriverName,
		DSN:     "env:SQUILL_REDACT_DSN",
	})
	if err == nil {
		t.Fatal("expected an error")
	}
	if strings.Contains(err.Error(), "topsecret") {
		t.Fatalf("error leaked the DSN: %v", err)
	}
	if !strings.Contains(err.Error(), "<dsn>") {
		t.Fatalf("error should mark the redacted DSN: %v", err)
	}
}
