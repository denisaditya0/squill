package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/internal/sqlcorpus"
)

func runArgs(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func TestListSources(t *testing.T) {
	code, out, errOut := runArgs("-list")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, want := range []string{"postgresql-regress", "sqlite-test", "mysql-test"} {
		if !strings.Contains(out, want) {
			t.Errorf("listing missing %q:\n%s", want, out)
		}
	}
}

func TestFlagHandling(t *testing.T) {
	if code, _, _ := runArgs("-h"); code != 0 {
		t.Fatalf("help exit = %d", code)
	}
	if code, _, errOut := runArgs("-nope"); code != 2 {
		t.Fatalf("bad flag exit = %d (%s)", code, errOut)
	}
}

func fixtureSrc(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	path := filepath.Join(root, "src", "test", "regress", "sql", "select.sql")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "SELECT 1;\nSELECT DISTINCT ON (a) a FROM t ORDER BY a;\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestHarvestOneSuite(t *testing.T) {
	src := fixtureSrc(t)
	out := t.TempDir()
	code, stdout, errOut := runArgs(
		"-src", src,
		"-out", out,
		"-dialect", "postgresql",
		"-root", "../..",
	)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !strings.Contains(stdout, "harvested 2 statements from 1 files") {
		t.Errorf("summary = %q", stdout)
	}
	if !strings.Contains(stdout, "reports: gap-report.md, reference.md") {
		t.Errorf("summary = %q", stdout)
	}
	for _, name := range []string{"gap-report.md", "reference.md", "manifest.json"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Errorf("missing %s: %v", name, err)
		}
	}
}

func TestQuietAndNoReports(t *testing.T) {
	src := fixtureSrc(t)
	out := t.TempDir()
	code, stdout, errOut := runArgs(
		"-src", src,
		"-out", out,
		"-dialect", "postgresql",
		"-quiet",
		"-no-report",
		"-no-reference",
	)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.Contains(stdout, "harvested") == false {
		t.Errorf("summary missing:\n%s", stdout)
	}
	if strings.Contains(stdout, "reports:") {
		t.Errorf("reports announced although disabled:\n%s", stdout)
	}
	if _, err := os.Stat(filepath.Join(out, "gap-report.md")); err == nil {
		t.Error("gap report written although disabled")
	}
}

func TestFailures(t *testing.T) {
	src := fixtureSrc(t)
	if code, _, errOut := runArgs("-src", src, "-out", ""); code != 1 || !strings.Contains(errOut, "OutDir") {
		t.Fatalf("empty out: exit %d, %s", code, errOut)
	}
	if code, _, errOut := runArgs("-src", src, "-out", t.TempDir(), "-dialect", "db2"); code != 1 || !strings.Contains(errOut, "db2") {
		t.Fatalf("unknown dialect: exit %d, %s", code, errOut)
	}
	if code, _, errOut := runArgs("-src", src, "-out", t.TempDir(), "-dialect", "postgresql", "-strict"); code != 1 {
		t.Fatalf("strict missing file: exit %d, %s", code, errOut)
	}
	if code, stdout, _ := runArgs("-src", src, "-out", t.TempDir(), "-dialect", "postgresql", "-no-report", "-no-reference"); code != 0 || !strings.Contains(stdout, fmt.Sprintf("skipped %d missing upstream file(s)", pgFileCount()-1)) {
		t.Fatalf("skip summary: exit %d, %s", code, stdout)
	}
}

// pgFileCount is how many PostgreSQL files the registry lists; the fixture tree
// writes exactly one of them.
func pgFileCount() int {
	for _, s := range sqlcorpus.Sources {
		if s.Dialect == sqlcorpus.DialectPostgreSQL {
			return len(s.Files)
		}
	}
	return 0
}
