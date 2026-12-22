package sqlcorpus

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	pgFixtureBody  = "-- a comment\nSELECT 1;\nSELECT DISTINCT ON (a) a FROM t ORDER BY a;\n"
	sqliteTestBody = "do_test select1-1.1 {\n  execsql {\n    SELECT 1;\n  }\n}\n"
	mysqlTestBody  = "--comment\nSELECT 1;\n"
)

// fixtureTree writes a miniature engine checkout: one file per suite, named so
// it matches the curated registry.
func fixtureTree(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for rel, body := range map[string]string{
		"src/test/regress/sql/select.sql": pgFixtureBody,
		"test/select1.test":               sqliteTestBody,
		"mysql-test/t/union.test":         mysqlTestBody,
	} {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// missingPerSuite is how many files the registry lists beyond the one fixture
// file per suite.
func missingPerSuite() int {
	n := 0
	for _, s := range Sources {
		n += len(s.Files) - 1
	}
	return n
}

func TestRunLocalCheckout(t *testing.T) {
	srcRoot := fixtureTree(t)
	out := t.TempDir()
	var log strings.Builder

	stats, err := Run(Config{
		Root:      "../..",
		SrcRoot:   srcRoot,
		OutDir:    out,
		Log:       func(format string, args ...any) { fmt.Fprintf(&log, format+"\n", args...) },
		Report:    true,
		Reference: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Files != 3 || stats.Statements != 4 {
		t.Fatalf("stats = %+v", stats)
	}
	if want := missingPerSuite(); stats.Skipped != want {
		t.Fatalf("skipped = %d want %d", stats.Skipped, want)
	}
	if !strings.Contains(log.String(), "postgresql-regress/select.sql: 2 statements") {
		t.Fatalf("log missing progress line:\n%s", log.String())
	}

	corpus := filepath.Join(out, "postgresql", "postgresql-regress__select.sql")
	data, err := os.ReadFile(corpus)
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	text := string(data)
	for _, want := range []string{
		"-- dialect: postgresql",
		"-- license: PostgreSQL License",
		"-- statements: 2 kept, 0 duplicate/dropped",
		"SELECT DISTINCT ON (a) a FROM t ORDER BY a;\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("corpus file missing %q:\n%s", want, text)
		}
	}

	var manifest Manifest
	raw, err := os.ReadFile(filepath.Join(out, "manifest.json"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	if manifest.Version != manifestVersion || len(manifest.Files) != 3 {
		t.Fatalf("manifest = %+v", manifest)
	}
	if manifest.Totals.Statements != 4 || manifest.Totals.ByDialect[DialectSQLite] != 1 {
		t.Fatalf("manifest totals = %+v", manifest.Totals)
	}
	if manifest.Files[0].SHA256 == "" || manifest.Files[0].Corpus == "" {
		t.Fatalf("manifest entry = %+v", manifest.Files[0])
	}

	report, err := os.ReadFile(filepath.Join(out, "gap-report.md"))
	if err != nil {
		t.Fatalf("read gap report: %v", err)
	}
	for _, want := range []string{
		"# Engine corpus gap report",
		"| postgresql | 1 | 2 | 0 |",
		"## Backlog the corpus proves is worth building",
		"## Implemented constructs the corpus exercises",
		"`select.distinct_on`",
		"`agg.filter`",
	} {
		if !strings.Contains(string(report), want) {
			t.Errorf("gap report missing %q:\n%s", want, report)
		}
	}

	ref, err := os.ReadFile(filepath.Join(out, "reference.md"))
	if err != nil {
		t.Fatalf("read reference: %v", err)
	}
	for _, want := range []string{
		"### `select.distinct_on`",
		"- status: `implemented`",
		"#### postgresql (1)",
		"```sql\nSELECT DISTINCT ON (a) a FROM t ORDER BY a;\n```",
	} {
		if !strings.Contains(string(ref), want) {
			t.Errorf("reference missing %q:\n%s", want, ref)
		}
	}
}

func TestRunIsDeterministic(t *testing.T) {
	srcRoot := fixtureTree(t)
	build := func() ([]byte, []byte) {
		out := t.TempDir()
		if _, err := Run(Config{Root: "../..", SrcRoot: srcRoot, OutDir: out, Report: true, Reference: true}); err != nil {
			t.Fatalf("Run: %v", err)
		}
		manifest, err := os.ReadFile(filepath.Join(out, "manifest.json"))
		if err != nil {
			t.Fatal(err)
		}
		report, err := os.ReadFile(filepath.Join(out, "gap-report.md"))
		if err != nil {
			t.Fatal(err)
		}
		return manifest, report
	}
	m1, r1 := build()
	m2, r2 := build()
	if string(m1) != string(m2) {
		t.Fatalf("manifest is not deterministic:\n%s\n%s", m1, m2)
	}
	if string(r1) != string(r2) {
		t.Fatalf("gap report is not deterministic")
	}
}

func TestRunDownloadsAndCaches(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/select.sql" {
			fmt.Fprint(w, pgFixtureBody)
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()

	cache := t.TempDir()
	cfg := Config{
		OutDir:   t.TempDir(),
		CacheDir: cache,
		Dialects: []string{DialectPostgreSQL},
		BaseURLs: map[string]string{"postgresql-regress": srv.URL},
	}
	stats, err := Run(cfg)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Files != 1 || stats.Statements != 2 {
		t.Fatalf("stats = %+v", stats)
	}
	if _, err := os.Stat(filepath.Join(cache, "postgresql-regress", "select.sql")); err != nil {
		t.Fatalf("cache miss after download: %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "postgresql-regress", "select.sql.missing")); err == nil {
		t.Fatal("existing file was marked missing")
	}

	// A second build must not need the network: the file is cached and the 404s
	// are remembered, so the unreachable base URL is never contacted.
	offline := Config{
		OutDir:   t.TempDir(),
		CacheDir: cache,
		Dialects: []string{DialectPostgreSQL},
		BaseURLs: map[string]string{"postgresql-regress": "http://127.0.0.1:1"},
	}
	stats2, err := Run(offline)
	if err != nil {
		t.Fatalf("offline Run: %v", err)
	}
	if stats2.Files != stats.Files || stats2.Statements != stats.Statements {
		t.Fatalf("offline build differs: %+v vs %+v", stats2, stats)
	}
}

func TestRunRejectsBadInput(t *testing.T) {
	if _, err := Run(Config{}); err == nil {
		t.Fatal("empty OutDir accepted")
	}
	if _, err := Run(Config{OutDir: t.TempDir(), Dialects: []string{"db2"}}); err == nil {
		t.Fatal("unknown dialect accepted")
	}
	srcRoot := fixtureTree(t)
	if _, err := Run(Config{SrcRoot: srcRoot, OutDir: t.TempDir(), Dialects: []string{DialectMySQL}, Strict: true}); err == nil {
		t.Fatal("strict mode accepted a missing upstream file")
	}
	// The reports need the catalog; a root without catalog/ must fail loudly
	// instead of emitting a report full of unknown constructs.
	if _, err := Run(Config{SrcRoot: srcRoot, OutDir: t.TempDir(), Root: t.TempDir(), Report: true}); err == nil {
		t.Fatal("missing catalog accepted for a report build")
	}
}

func TestRunWithoutReportsSkipsCatalog(t *testing.T) {
	srcRoot := fixtureTree(t)
	stats, err := Run(Config{SrcRoot: srcRoot, OutDir: t.TempDir(), Root: t.TempDir()})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if stats.Files != 3 {
		t.Fatalf("stats = %+v", stats)
	}
}
