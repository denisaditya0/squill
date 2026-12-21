package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

const sampleCatalog = `{
  "version": 1,
  "dialects": [
    {"id": "postgresql", "name": "postgresql"},
    {"id": "mysql", "name": "mysql"}
  ],
  "constructs": [
    {"id": "a.one", "area": "select", "kind": "clause", "node": "One", "status": "implemented", "dialects": "all"},
    {"id": "a.two", "area": "insert", "kind": "clause", "node": "Two", "status": "planned", "dialects": ["postgresql"]},
    {"id": "a.three", "area": "exec", "kind": "exec", "node": "Three", "status": "implemented", "dialects": "all"}
  ]
}`

func TestRunWritesAndChecks(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "postgresql.json"),
		`{"dialect":"postgresql","source":"pg_proc","harvested_at":"2026-12-21","server_version":"17.0","functions":[{"name":"abs"},{"name":"now"}]}`)

	var out bytes.Buffer
	if err := run(root, false, &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	summary := out.String()
	for _, want := range []string{"2/3 implemented (66.7%)", "postgresql", "2 harvested"} {
		if !strings.Contains(summary, want) {
			t.Errorf("summary missing %q:\n%s", want, summary)
		}
	}

	pagePath := filepath.Join(root, "docs", "catalog.html")
	page, err := os.ReadFile(pagePath)
	if err != nil {
		t.Fatalf("read generated page: %v", err)
	}
	for _, want := range []string{"2 / 3", "66.7%", "a.two", "pg_proc", "not harvested", "mysql"} {
		if !strings.Contains(string(page), want) {
			t.Errorf("generated page missing %q", want)
		}
	}

	// Check passes right after writing.
	if err := run(root, true, &out); err != nil {
		t.Fatalf("check after write: %v", err)
	}

	// CRLF working-tree copy still passes the check.
	writeTestFile(t, pagePath, strings.ReplaceAll(string(page), "\n", "\r\n"))
	if err := run(root, true, &out); err != nil {
		t.Fatalf("check with CRLF: %v", err)
	}

	// Changing the catalog without regenerating makes -check fail.
	changed := strings.Replace(sampleCatalog, `"id": "a.two", "area": "insert", "kind": "clause", "node": "Two", "status": "planned"`, `"id": "a.two", "area": "insert", "kind": "clause", "node": "Two", "status": "implemented"`, 1)
	if changed == sampleCatalog {
		t.Fatal("test setup: replacement did not apply")
	}
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), changed)
	if err := run(root, true, &out); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("check after catalog change = %v, want out-of-date error", err)
	}
	// Regenerating fixes it.
	if err := run(root, false, &out); err != nil {
		t.Fatalf("regenerate: %v", err)
	}
	if err := run(root, true, &out); err != nil {
		t.Fatalf("check after regenerate: %v", err)
	}
}

func TestLoadCatalogValidation(t *testing.T) {
	tests := []struct {
		name    string
		content string
		wantErr string
	}{
		{
			name: "duplicate id",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"planned","dialects":"all"},
				{"id":"x","area":"select","kind":"clause","node":"X2","status":"planned","dialects":"all"}]}`,
			wantErr: `duplicate construct id "x"`,
		},
		{
			name: "unknown dialect",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"planned","dialects":["nope"]}]}`,
			wantErr: `unknown dialect "nope"`,
		},
		{
			name: "invalid status",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"done","dialects":"all"}]}`,
			wantErr: `invalid status "done"`,
		},
		{
			name: "missing dialects",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"planned"}]}`,
			wantErr: "missing dialects",
		},
		{
			name: "bad dialect string",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"planned","dialects":"some"}]}`,
			wantErr: `dialects string must be "all"`,
		},
		{
			name: "unknown field",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[
				{"id":"x","area":"select","kind":"clause","node":"X","status":"planned","dialects":"all","extra":1}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "unsupported version",
			content: `{"version":2,"dialects":[],"constructs":[]}`,
			wantErr: "unsupported version 2",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), tc.content)
			_, err := loadCatalog(root)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestFunctionSnapshotValidation(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "bad.json"), `{"dialect":"oracle","functions":[]}`)
	if _, err := loadCatalog(root); err != nil {
		t.Fatal(err)
	}
	c, _ := loadCatalog(root)
	if _, err := loadFunctions(root, c); err == nil || !strings.Contains(err.Error(), "unknown dialect") {
		t.Fatalf("loadFunctions error = %v, want unknown dialect", err)
	}
}

// TestRepoCatalog checks the real catalog parses, validates and produces a
// consistent report. It intentionally does not require docs/catalog.html to be
// up to date here; CI runs `go run ./cmd/catalog -check` for that.
func TestRepoCatalog(t *testing.T) {
	root := filepath.Join("..", "..")
	c, err := loadCatalog(root)
	if err != nil {
		t.Fatalf("loadCatalog(repo): %v", err)
	}
	fns, err := loadFunctions(root, c)
	if err != nil {
		t.Fatalf("loadFunctions(repo): %v", err)
	}
	r := buildReport(c, fns)
	if r.Total != len(c.Constructs) {
		t.Errorf("report total = %d, want %d", r.Total, len(c.Constructs))
	}
	if r.Implemented+r.Planned != r.Total {
		t.Errorf("implemented %d + planned %d != total %d", r.Implemented, r.Planned, r.Total)
	}
	if r.Implemented == 0 || r.Planned == 0 {
		t.Errorf("expected both implemented and planned constructs, got %d/%d", r.Implemented, r.Planned)
	}
	for _, d := range r.Dialects {
		if d.Total == 0 {
			t.Errorf("dialect %q has no applicable constructs", d.ID)
		}
		if d.Implemented+d.Planned != d.Total {
			t.Errorf("dialect %q counts inconsistent: %d+%d != %d", d.ID, d.Implemented, d.Planned, d.Total)
		}
	}
	if len(r.Functions) != len(c.Dialects) {
		t.Errorf("functions rows = %d, want one per dialect (%d)", len(r.Functions), len(c.Dialects))
	}
}
