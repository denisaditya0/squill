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
		// snippet + feature-first hub with buttons to the sub pages
		"Snippets", "Features", "Explore", "ToRawSQL", "Function matrix",
		"Runnable examples", "fail-closed matrices", "Derived dialects",
		"catalog.html", "functions.html", "examples.html", "coverage.html",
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
	for _, want := range []string{
		// catalog progress derived from catalog/constructs.json
		"66.7% implemented", "66.7%", "a.two", "Planned backlog (1)", "Function inventories", "functions.html",
		// feature matrix derived from features.go at build time
		"Dialect support matrix", "ILIKE", "oracle (11g)", "emulated", "unsupported",
		// coverage cards derived from coverage.out
		"Coverage &amp; test map", "all packages", "52.9%", "squill/exec", "50.0%", "statement coverage",
		// function snapshot count derived from catalog/functions
		"1 / 2",
		// codegen maps
		"Code generation", "catalog/codegen",
	} {
		if !strings.Contains(catalogPage, want) {
			t.Errorf("catalog.html missing %q", want)
		}
	}

	functionsPage := readFile(t, filepath.Join(out, "functions.html"))
	for _, want := range []string{
		"Function support matrix", "Function inventories (harvested)",
		"least", "coalesce", "native", "unsupported", "oracle (12c",
		"pg_proc", "harvested", "not harvested",
	} {
		if !strings.Contains(functionsPage, want) {
			t.Errorf("functions.html missing %q", want)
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
	catalogPage := readFile(t, filepath.Join(out, "catalog.html"))
	if !strings.Contains(catalogPage, "Coverage profile not provided") {
		t.Error("catalog.html should explain missing coverage profile")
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
	for _, want := range []string{"Snippets", "Features", "Explore", "catalog.html", "functions.html", "examples.html", "coverage.html"} {
		if !strings.Contains(index, want) {
			t.Errorf("repo index.html missing %q", want)
		}
	}
	catalogPage := readFile(t, filepath.Join(out, "catalog.html"))
	for _, want := range []string{
		"Construct coverage", "Function inventories", "Planned backlog",
		"Dialect support matrix", "Coverage profile not provided",
		"Code generation", "catalog/codegen", "examples.html", "functions.html",
	} {
		if !strings.Contains(catalogPage, want) {
			t.Errorf("repo catalog.html missing %q", want)
		}
	}

	functionsPage := readFile(t, filepath.Join(out, "functions.html"))
	for _, want := range []string{
		"Function snippets", "Function support matrix", "Function inventories (harvested)",
		"squill.Func[float64]", "least", "date_trunc", "native", "unsupported",
		"pg_proc", "harvested",
	} {
		if !strings.Contains(functionsPage, want) {
			t.Errorf("repo functions.html missing %q", want)
		}
	}

	// The examples page is generated from the repository's own example_test.go
	// files, so it must carry the godoc example names and asserted outputs.
	examplesPage := readFile(t, filepath.Join(out, "examples.html"))
	for _, want := range []string{
		"Package <code>squill</code>",
		"<code>SelectBuilder.Clone</code>",
		"<code>SelectBuilder.Window</code>",
		"Package <code>pg</code>",
		"Package <code>codegen</code>",
		"<code>ParseSchemaJSON</code>",
		"<code>ParseDDL.unsupported</code>",
		"func ExampleSelectBuilder_Clone()",
		"func ExampleGenerate()",
		`SELECT &#34;users&#34;.&#34;id&#34;`,
	} {
		if !strings.Contains(examplesPage, want) {
			t.Errorf("repo examples.html missing %q", want)
		}
	}
}

const testExampleFile = `package squill_test

import "fmt"

func Example() {
	fmt.Println("hi")
	// Output:
	// hi
}

func ExampleSelectBuilder_Clone() {
	fmt.Println("one")
	fmt.Println("two")
	// Output:
	// one
	// two
}

func notAnExample() {}
`

func TestParseExampleFile(t *testing.T) {
	docs, err := parseExampleFile("example_test.go", []byte(testExampleFile))
	if err != nil {
		t.Fatalf("parseExampleFile: %v", err)
	}
	if len(docs) != 2 {
		t.Fatalf("docs = %d, want 2 (non-Example functions are skipped)", len(docs))
	}
	if docs[0].Name != "Example" || docs[0].Title != "package example" {
		t.Errorf("first doc = %+v, want Example/package example", docs[0])
	}
	if got, want := docs[1].Title, "SelectBuilder.Clone"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	if got, want := docs[1].Output, "one\ntwo"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
	if !strings.Contains(docs[1].Code, "func ExampleSelectBuilder_Clone()") ||
		!strings.Contains(docs[1].Code, `fmt.Println("two")`) {
		t.Errorf("code missing body:\n%s", docs[1].Code)
	}
	if strings.Contains(docs[1].Code, "// Output:") {
		t.Errorf("code should stop at the function end (no trailing Output comment):\n%s", docs[1].Code)
	}
}

func TestExtractExamplesInternalPackages(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "gen", "example_test.go"),
		"package codegen_test\n\nfunc ExampleParseDDL() {}\n")
	groups, err := extractExamples(root)
	if err != nil {
		t.Fatalf("extractExamples: %v", err)
	}
	if len(groups) != 1 || groups[0].Package != "codegen" || len(groups[0].Examples) != 1 {
		t.Fatalf("groups = %+v, want one codegen example", groups)
	}
	if groups[0].Examples[0].Name != "ExampleParseDDL" {
		t.Errorf("example = %+v", groups[0].Examples[0])
	}
}

func TestExtractExamplesSkipsMissingPackages(t *testing.T) {
	root := t.TempDir()
	groups, err := extractExamples(root)
	if err != nil || len(groups) != 0 {
		t.Fatalf("empty root = %v, %v; want no groups, no error", groups, err)
	}

	writeTestFile(t, filepath.Join(root, "pg", "example_test.go"), "package pg_test\n\nfunc ExampleTIn() {}\n")
	groups, err = extractExamples(root)
	if err != nil {
		t.Fatalf("extractExamples: %v", err)
	}
	if len(groups) != 1 || groups[0].Package != "pg" || len(groups[0].Examples) != 1 {
		t.Fatalf("groups = %+v, want one pg example", groups)
	}
	if groups[0].Examples[0].Title != "TIn" || groups[0].Examples[0].Output != "" {
		t.Errorf("example = %+v, want TIn with empty output", groups[0].Examples[0])
	}
}

func TestRunWritesExamplesPage(t *testing.T) {
	root := testRoot(t, false)
	writeTestFile(t, filepath.Join(root, "example_test.go"), testExampleFile)

	out := filepath.Join(t.TempDir(), "site")
	var log bytes.Buffer
	if err := Run(root, out, "", &log); err != nil {
		t.Fatalf("run: %v", err)
	}
	page := readFile(t, filepath.Join(out, "examples.html"))
	for _, want := range []string{
		"Package <code>squill</code>",
		"<code>SelectBuilder.Clone</code>",
		"func ExampleSelectBuilder_Clone()",
		"one",
		"two",
		"example_test.go",
		"Filter snippets",
		"data-copy",
		"pkg-squill",
	} {
		if !strings.Contains(page, want) {
			t.Errorf("examples.html missing %q", want)
		}
	}
	if !strings.Contains(readFile(t, filepath.Join(out, "index.html")), "examples.html") {
		t.Error("index.html should link to examples.html")
	}
	if !strings.Contains(log.String(), "examples.html") {
		t.Errorf("log missing examples.html: %s", log.String())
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

func TestExtractExamplesScansAllTestFiles(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "pg", "example_test.go"), "package pg_test\n\nfunc ExampleA() {}\n")
	writeTestFile(t, filepath.Join(root, "pg", "examples_extra_test.go"), "package pg_test\n\nfunc ExampleB() {}\n")

	groups, err := extractExamples(root)
	if err != nil {
		t.Fatalf("extractExamples: %v", err)
	}
	if len(groups) != 1 || groups[0].Package != "pg" || len(groups[0].Examples) != 2 {
		t.Fatalf("groups = %+v, want one pg group with two examples", groups)
	}
	names := []string{groups[0].Examples[0].Name, groups[0].Examples[1].Name}
	files := []string{groups[0].Examples[0].File, groups[0].Examples[1].File}
	if names[0] != "ExampleA" || names[1] != "ExampleB" {
		t.Errorf("example order = %v, want [ExampleA ExampleB]", names)
	}
	if files[0] != "example_test.go" || files[1] != "examples_extra_test.go" {
		t.Errorf("file order = %v, want sorted filenames", files)
	}
}
