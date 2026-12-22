package catalog

import (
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

func TestLoadAndReport(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "postgresql.json"),
		`{"dialect":"postgresql","source":"pg_proc","harvested_at":"2026-12-21","server_version":"17.0","functions":[{"name":"abs"},{"name":"now"}]}`)

	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	fns, err := LoadFunctions(root, c)
	if err != nil {
		t.Fatalf("LoadFunctions: %v", err)
	}
	r := BuildReport(c, fns)

	if r.Total != 3 || r.Implemented != 2 || r.Planned != 1 {
		t.Errorf("counts = total %d implemented %d planned %d, want 3/2/1", r.Total, r.Implemented, r.Planned)
	}
	if got := len(r.Dialects); got != 2 {
		t.Fatalf("dialect rows = %d, want 2", got)
	}
	if d := r.Dialects[0]; d.ID != "postgresql" || d.Total != 3 || d.Implemented != 2 || d.Planned != 1 {
		t.Errorf("postgresql = %+v", d)
	}
	if d := r.Dialects[1]; d.ID != "mysql" || d.Total != 2 || d.Implemented != 2 || d.Planned != 0 {
		t.Errorf("mysql = %+v", d)
	}
	if len(r.PlannedItems) != 1 || r.PlannedItems[0].ID != "a.two" || r.PlannedItems[0].Dialects != "postgresql" {
		t.Errorf("planned items = %+v", r.PlannedItems)
	}
	if len(r.Functions) != 2 {
		t.Fatalf("function rows = %d, want 2", len(r.Functions))
	}
	if f := r.Functions[0]; !f.Harvested || f.Count != 2 || f.Source != "pg_proc" {
		t.Errorf("postgresql functions = %+v", f)
	}
	if f := r.Functions[1]; f.Harvested {
		t.Errorf("mysql functions should not be harvested: %+v", f)
	}
	// Area order: select, insert, ..., exec (exec after insert in areaOrder).
	if len(r.Areas) != 3 || r.Areas[0].Area != "select" || r.Areas[1].Area != "insert" || r.Areas[2].Area != "exec" {
		t.Errorf("areas = %+v", r.Areas)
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
		{
			name:    "no dialects",
			content: `{"version":1,"dialects":[],"constructs":[]}`,
			wantErr: "no dialects declared",
		},
		{
			name:    "trailing data",
			content: `{"version":1,"dialects":[{"id":"pg","name":"pg"}],"constructs":[]} {"extra":true}`,
			wantErr: "unexpected trailing data",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), tc.content)
			_, err := Load(root)
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestLoadFunctionsValidation(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	c, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, filepath.Join(root, "catalog", "functions", "bad.json"), `{"dialect":"oracle","functions":[]}`)
	if _, err := LoadFunctions(root, c); err == nil || !strings.Contains(err.Error(), "unknown dialect") {
		t.Fatalf("error = %v, want unknown dialect", err)
	}

	writeTestFile(t, filepath.Join(root, "catalog", "functions", "bad.json"), `{not json`)
	if _, err := LoadFunctions(root, c); err == nil || !strings.Contains(err.Error(), "invalid character") {
		t.Fatalf("error = %v, want invalid json error", err)
	}

	// Duplicate snapshots for the same dialect are rejected.
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "a.json"), `{"dialect":"postgresql","functions":[]}`)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "b.json"), `{"dialect":"postgresql","functions":[]}`)
	if _, err := LoadFunctions(root, c); err == nil || !strings.Contains(err.Error(), "duplicate function snapshot") {
		t.Fatalf("error = %v, want duplicate snapshot error", err)
	}
}

// TestRepoCatalog checks the real catalog parses, validates and produces a
// consistent report.
func TestRepoCatalog(t *testing.T) {
	root := filepath.Join("..", "..")
	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load(repo): %v", err)
	}
	fns, err := LoadFunctions(root, c)
	if err != nil {
		t.Fatalf("LoadFunctions(repo): %v", err)
	}
	r := BuildReport(c, fns)
	if r.Total != len(c.Constructs) {
		t.Errorf("report total = %d, want %d", r.Total, len(c.Constructs))
	}
	if r.Implemented+r.Planned != r.Total {
		t.Errorf("implemented %d + planned %d != total %d", r.Implemented, r.Planned, r.Total)
	}
	if r.Implemented == 0 {
		t.Errorf("expected implemented constructs, got %d/%d", r.Implemented, r.Total)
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

func TestLoadTypes(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "types", "postgresql.json"),
		`{"dialect":"postgresql","source":"pg_catalog.pg_type","harvested_at":"2026-12-21","server_version":"16.0","types":[{"name":"jsonb"},{"name":"text"}]}`)

	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	types, err := LoadTypes(root, c)
	if err != nil {
		t.Fatalf("LoadTypes: %v", err)
	}
	if len(types) != 2 {
		t.Fatalf("type rows = %d, want 2", len(types))
	}
	if ty := types[0]; !ty.Harvested || ty.Count != 2 || ty.Source != "pg_catalog.pg_type" {
		t.Errorf("postgresql types = %+v", ty)
	}
	if ty := types[1]; ty.Harvested || ty.Count != 0 {
		t.Errorf("mysql types should not be harvested: %+v", ty)
	}

	// Validation errors: unknown dialect, duplicate snapshot, bad JSON.
	for _, tc := range []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown dialect", `{"dialect":"oracle","types":[]}`, "unknown dialect"},
		{"bad json", `{not json`, "invalid character"},
	} {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
		writeTestFile(t, filepath.Join(root, "catalog", "types", "bad.json"), tc.content)
		c, err := Load(root)
		if err != nil {
			t.Fatalf("%s: Load: %v", tc.name, err)
		}
		if _, err := LoadTypes(root, c); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: error = %v, want substring %q", tc.name, err, tc.wantErr)
		}
	}

	root = t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "types", "a.json"), `{"dialect":"postgresql","types":[]}`)
	writeTestFile(t, filepath.Join(root, "catalog", "types", "b.json"), `{"dialect":"postgresql","types":[]}`)
	c, err = Load(root)
	if err != nil {
		t.Fatalf("Load dup: %v", err)
	}
	if _, err := LoadTypes(root, c); err == nil || !strings.Contains(err.Error(), "duplicate type snapshot") {
		t.Errorf("duplicate error = %v", err)
	}
}

func TestLoadCodegenMaps(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "codegen", "postgresql.json"),
		`{"dialect":"postgresql","default":"alias","types":[{"sql":"bigint","go":"int64"},{"sql":"text","go":"string"}]}`)

	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	maps, err := LoadCodegenMaps(root, c)
	if err != nil {
		t.Fatalf("LoadCodegenMaps: %v", err)
	}
	if len(maps) != 2 {
		t.Fatalf("rows = %d, want 2", len(maps))
	}
	if m := maps[0]; !m.Defined || m.Count != 2 || m.File != "postgresql.json" || m.Default != "alias" {
		t.Errorf("postgresql map = %+v", m)
	}
	if m := maps[1]; m.Defined || m.Count != 0 {
		t.Errorf("mysql map should be undefined: %+v", m)
	}

	for _, tc := range []struct {
		name    string
		content string
		wantErr string
	}{
		{"unknown dialect", `{"dialect":"oracle","types":[{"sql":"a","go":"string"}]}`, "unknown dialect"},
		{"bad json", `{not json`, "invalid character"},
		{"bad default", `{"dialect":"postgresql","default":"magic","types":[{"sql":"a","go":"string"}]}`, "unknown default"},
		{"no types", `{"dialect":"postgresql","types":[]}`, "no types"},
		{"missing go", `{"dialect":"postgresql","types":[{"sql":"a"}]}`, "missing sql or go"},
		{"dup type", `{"dialect":"postgresql","types":[{"sql":"a","go":"string"},{"sql":"A","go":"string"}]}`, "duplicate type"},
		{"bad import", `{"dialect":"postgresql","types":[{"sql":"a","go":"big.Int","imports":["math/big"]}]}`, "not allowed"},
		{"unknown field", `{"dialect":"postgresql","types":[{"sql":"a","go":"string"}],"extra":1}`, "unknown field"},
	} {
		root := t.TempDir()
		writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
		writeTestFile(t, filepath.Join(root, "catalog", "codegen", "bad.json"), tc.content)
		c, err := Load(root)
		if err != nil {
			t.Fatalf("%s: Load: %v", tc.name, err)
		}
		if _, err := LoadCodegenMaps(root, c); err == nil || !strings.Contains(err.Error(), tc.wantErr) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.wantErr)
		}
	}
}

func TestCountArrayElements(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want int
	}{
		{"empty", `[]`, 0},
		{"null", `null`, 0},
		{"blank", ` `, 0},
		{"objects", `[{"a":1},{"b":[1,2,{"c":3}]},{"d":"x,y]"}]`, 3},
		{"scalars", `[1,"two",true,null]`, 4},
		{"nested arrays", `[[1,2],[3,4],[]]`, 3},
		{"single string", `["a]b"]`, 1},
		{"whitespace", "\n [ { } , { } ] \n", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := countArrayElements([]byte(tc.in))
			if err != nil {
				t.Fatalf("countArrayElements(%q): %v", tc.in, err)
			}
			if got != tc.want {
				t.Errorf("countArrayElements(%q) = %d, want %d", tc.in, got, tc.want)
			}
		})
	}

	for _, bad := range []string{`{"a":1}`, `"str"`, `[1,2`, `[1,`} {
		if _, err := countArrayElements([]byte(bad)); err == nil {
			t.Errorf("countArrayElements(%q) should fail", bad)
		}
	}
}

func TestLoadFunctionsCountsWithoutMaterialising(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), sampleCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "p1.json"), `{
  "dialect": "mysql",
  "source": "test",
  "functions": [{"name": "now"}, {"name": "lower"}, {"name": "upper"}]
}`)

	c, err := Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	sums, err := LoadFunctions(root, c)
	if err != nil {
		t.Fatalf("LoadFunctions: %v", err)
	}
	for _, s := range sums {
		if s.Dialect == "mysql" {
			if !s.Harvested || s.Count != 3 {
				t.Fatalf("mysql summary = %+v, want harvested with count 3", s)
			}
			return
		}
	}
	t.Fatalf("no summary for mysql in %+v", sums)
}
