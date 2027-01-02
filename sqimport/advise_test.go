package sqimport

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill/schema"
)

func TestAdviseClean(t *testing.T) {
	rep, err := Advise(PostgreSQL, []byte("SELECT id, name FROM users WHERE active = true"))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocked {
		t.Fatalf("unexpected block: %+v", rep.Findings)
	}
	if !rep.Portable {
		t.Errorf("expected portable, got findings: %v", rep.Findings)
	}
}

func TestAdviseParseError(t *testing.T) {
	rep, err := Advise(PostgreSQL, []byte("SELECT * FROM"))
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Blocked {
		t.Fatal("expected blocked on parse error")
	}
	if len(rep.Findings) != 1 || rep.Findings[0].Kind != "parse" {
		t.Fatalf("expected one parse finding, got %+v", rep.Findings)
	}
	if rep.Findings[0].Line == 0 {
		t.Errorf("expected positioned finding, got %+v", rep.Findings[0])
	}
}

func TestAdviseFeatureCells(t *testing.T) {
	// DISTINCT ON is native on PostgreSQL: no finding.
	rep, err := Advise(PostgreSQL, []byte("SELECT DISTINCT ON (id) id FROM t"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range rep.Findings {
		if f.Feature == "DISTINCT ON" {
			t.Errorf("unexpected DISTINCT ON finding on postgres: %v", f)
		}
	}
	// On MySQL DISTINCT ON is unsupported: must fail closed with a finding.
	rep, err = Advise(MySQL, []byte("SELECT DISTINCT ON (id) id FROM t"))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, f := range rep.Findings {
		if f.Feature == "DISTINCT ON" && f.Level == "unsupported" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected unsupported DISTINCT ON finding on mysql, got %+v", rep.Findings)
	}
	// Emulation levels are reported, never silently applied: MySQL OFFSET
	// without LIMIT is emulated.
	rep, err = Advise(MySQL, []byte("SELECT id FROM t LIMIT 10 OFFSET 5"))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocked {
		t.Errorf("LIMIT+OFFSET should render on mysql: %+v", rep.Findings)
	}
}

func TestAdviseAllAndSummary(t *testing.T) {
	script := []byte("SELECT id FROM users;\nSELECT * FROM;\n")
	reps, err := AdviseAll(PostgreSQL, script)
	if err != nil {
		t.Fatal(err)
	}
	if len(reps) != 2 {
		t.Fatalf("expected 2 advisories, got %d", len(reps))
	}
	if reps[1].Blocked {
		// second statement is a parse error -> blocked
	} else {
		t.Errorf("expected blocked second statement: %+v", reps[1].Findings)
	}
	sum := Summary(reps)
	if !strings.Contains(sum, "blocked") {
		t.Errorf("summary should mention blocked, got %q", sum)
	}
}

func TestScanFeaturesDirect(t *testing.T) {
	stmt, err := schema.ParseSQL([]byte("SELECT id FROM t FOR UPDATE SKIP LOCKED"))
	if err != nil {
		t.Fatal(err)
	}
	fs := scanFeatures(PostgreSQL, stmt)
	for _, f := range fs {
		if f.Level == "unsupported" {
			t.Errorf("pg should support locking: %+v", fs)
		}
	}
}
