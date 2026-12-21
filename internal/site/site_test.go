package site

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testCatalog = `{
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

const testGoMod = "module github.com/denisaditya0/squill\n\ngo 1.24\n"

const testCoverage = `mode: set
github.com/denisaditya0/squill/a.go:1.1,2.2 4 1
github.com/denisaditya0/squill/b.go:3.1,4.2 1 0
github.com/denisaditya0/squill/exec/x.go:1.1,2.2 5 1
github.com/denisaditya0/squill/exec/y.go:1.1,2.2 5 0
github.com/denisaditya0/squill/pg/p.go:1.1,2.2 2 0
`

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func testRoot(t *testing.T, withCoverage bool) string {
	t.Helper()
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "go.mod"), testGoMod)
	writeTestFile(t, filepath.Join(root, "catalog", "constructs.json"), testCatalog)
	writeTestFile(t, filepath.Join(root, "catalog", "functions", "postgresql.json"),
		`{"dialect":"postgresql","source":"pg_proc","harvested_at":"2026-12-21","server_version":"17.0","functions":[{"name":"abs"},{"name":"now"}]}`)
	if withCoverage {
		writeTestFile(t, filepath.Join(root, "coverage.out"), testCoverage)
	}
	return root
}

func TestLoadCoverage(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "coverage.out"), testCoverage)

	cov, err := loadCoverage(filepath.Join(root, "coverage.out"), "github.com/denisaditya0/squill", "squill")
	if err != nil {
		t.Fatalf("loadCoverage: %v", err)
	}
	if cov == nil {
		t.Fatal("expected coverage summary")
	}
	if len(cov.Cards) != 3 {
		t.Fatalf("cards = %+v, want all packages + squill + squill/exec", cov.Cards)
	}
	want := []struct {
		name    string
		covered int
		total   int
		pct     string
	}{
		{"all packages", 9, 17, "52.9%"},
		{"squill", 4, 5, "80.0%"},
		{"squill/exec", 5, 10, "50.0%"},
	}
	for i, w := range want {
		c := cov.Cards[i]
		if c.Name != w.name || c.Covered != w.covered || c.Total != w.total || fmt.Sprintf("%.1f%%", c.Percent) != w.pct {
			t.Errorf("card %d = %s %d/%d %.1f%%, want %s %d/%d %s", i, c.Name, c.Covered, c.Total, c.Percent, w.name, w.covered, w.total, w.pct)
		}
	}
}

func TestLoadCoverageErrors(t *testing.T) {
	root := t.TempDir()
	bad := filepath.Join(root, "bad.out")
	writeTestFile(t, bad, "mode: set\nnot a coverage line\n")
	if _, err := loadCoverage(bad, "github.com/denisaditya0/squill", "squill"); err == nil || !strings.Contains(err.Error(), "cannot parse coverage line") {
		t.Fatalf("bad line error = %v", err)
	}
	empty := filepath.Join(root, "empty.out")
	writeTestFile(t, empty, "mode: set\n")
	if _, err := loadCoverage(empty, "github.com/denisaditya0/squill", "squill"); err == nil || !strings.Contains(err.Error(), "no statements") {
		t.Fatalf("empty profile error = %v", err)
	}
	if cov, err := loadCoverage(filepath.Join(root, "missing.out"), "github.com/denisaditya0/squill", "squill"); err != nil || cov != nil {
		t.Fatalf("missing profile = %v, %v; want nil, nil", cov, err)
	}
}

func TestRunBuildsSiteFromSources(t *testing.T) {
	root := testRoot(t, true)
	out := filepath.Join(t.TempDir(), "site")
	var log bytes.Buffer
	if err := Run(root, out, "coverage.out", &log); err != nil {
		t.Fatalf("run: %v", err)
	}

	index := readFile(t, filepath.Join(out, "index.html"))
	for _, want := range []string{
		// catalog progress derived from catalog/constructs.json
		"<strong>2 / 3</strong>", "66.7%", "1 planned",
		// feature matrix derived from features.go at build time
		"Dialect support matrix", "ILIKE", "oracle (11g)", "emulated", "unsupported",
		// coverage cards derived from coverage.out
		"Coverage &amp; test map", "all packages", "52.9%", "squill/exec", "50.0%", "9 / 17 statements",
		// function snapshot count derived from catalog/functions
		"1 / 2",
	} {
		if !strings.Contains(index, want) {
			t.Errorf("index.html missing %q", want)
		}
	}
	for _, stale := range []string{"81.7%", "78.6%", "97 / 153"} {
		if strings.Contains(index, stale) {
			t.Errorf("index.html contains hardcoded stale value %q", stale)
		}
	}

	catalogPage := readFile(t, filepath.Join(out, "catalog.html"))
	for _, want := range []string{"2 / 3", "66.7%", "a.two", "pg_proc", "not harvested", "Planned backlog (1)"} {
		if !strings.Contains(catalogPage, want) {
			t.Errorf("catalog.html missing %q", want)
		}
	}
	if _, err := os.Stat(filepath.Join(out, ".nojekyll")); err != nil {
		t.Errorf(".nojekyll not written: %v", err)
	}
	if !strings.Contains(log.String(), "wrote") {
		t.Errorf("log missing summary: %s", log.String())
	}
}

func TestRunWithoutCoverage(t *testing.T) {
	root := testRoot(t, false)
	out := filepath.Join(t.TempDir(), "site")
	var log bytes.Buffer
	if err := Run(root, out, "coverage.out", &log); err != nil {
		t.Fatalf("run: %v", err)
	}
	index := readFile(t, filepath.Join(out, "index.html"))
	if !strings.Contains(index, "Coverage profile not provided") {
		t.Error("index.html should explain missing coverage profile")
	}
	if !strings.Contains(log.String(), "not found") {
		t.Errorf("log should note missing coverage: %s", log.String())
	}
}

func TestRunMalformedCoverage(t *testing.T) {
	root := testRoot(t, false)
	writeTestFile(t, filepath.Join(root, "coverage.out"), "mode: set\nbroken\n")
	if err := Run(root, filepath.Join(t.TempDir(), "site"), "coverage.out", &bytes.Buffer{}); err == nil {
		t.Fatal("expected error for malformed coverage profile")
	}
}

func TestRunRepo(t *testing.T) {
	out := filepath.Join(t.TempDir(), "site")
	var log bytes.Buffer
	if err := Run(filepath.Join("..", ".."), out, "", &log); err != nil {
		t.Fatalf("Run(repo): %v", err)
	}
	index := readFile(t, filepath.Join(out, "index.html"))
	for _, want := range []string{"Dialect support matrix", "Surface progress", "What's inside today", "Backlog", "Coverage profile not provided"} {
		if !strings.Contains(index, want) {
			t.Errorf("repo index.html missing %q", want)
		}
	}
	catalogPage := readFile(t, filepath.Join(out, "catalog.html"))
	for _, want := range []string{"Construct coverage", "Function inventories", "Planned backlog"} {
		if !strings.Contains(catalogPage, want) {
			t.Errorf("repo catalog.html missing %q", want)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}
