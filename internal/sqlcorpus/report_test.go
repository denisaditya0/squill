package sqlcorpus

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill/internal/catalog"
)

func testCatalog() *catalog.Catalog {
	return &catalog.Catalog{Constructs: []catalog.Construct{
		{ID: "select.basic", Node: "DB.Select", Status: catalog.StatusImplemented, Dialects: []string{"postgresql"}},
		{ID: "insert.on_conflict", Node: "OnConflict", Status: catalog.StatusPlanned, Dialects: []string{"postgresql", "sqlite"}},
		{ID: "agg.filter", Node: "Aggregate.Filter", Status: catalog.StatusImplemented},
	}}
}

func testStats() *Stats {
	return &Stats{
		Files:      2,
		Statements: 3,
		Duplicates: 1,
		Skipped:    2,
		ByDialect: map[string]*DialectStats{
			DialectPostgreSQL: {Files: 2, Statements: 3, Duplicates: 1},
		},
	}
}

func TestGapReportPlannedAndImplemented(t *testing.T) {
	f := newFindings()
	f.add(DialectPostgreSQL, "SELECT a | b FROM t", []string{"select.basic"})
	f.add(DialectPostgreSQL, "INSERT INTO t VALUES (1) ON CONFLICT (a) DO NOTHING", []string{"insert.on_conflict"})

	got := gapReport(testStats(), f, testCatalog())
	for _, want := range []string{
		"| postgresql | 2 | 3 | 1 |",
		"The corpus exercises 1 of the 2 implemented constructs (50.0%).",
		"2 upstream file(s) were missing and skipped.",
		"| `insert.on_conflict` | OnConflict | 1 | postgresql |",
		"| `select.basic` | 1 | postgresql |",
		"`agg.filter`",
		"1 of 3 statements (33.3%) matched no detector",
		"`INSERT INTO t VALUES (1) ON CONFLICT (a) DO NOTHING`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("gap report missing %q:\n%s", want, got)
		}
	}
	if strings.Contains(got, "| `select.basic` | DB.Select") {
		t.Error("implemented construct listed as backlog")
	}
}

func TestGapReportEmptySections(t *testing.T) {
	f := newFindings()
	f.add(DialectSQLite, "SELECT 1", []string{"select.basic"})
	got := gapReport(testStats(), f, testCatalog())
	if !strings.Contains(got, "_None: every construct detected in the corpus is already implemented._") {
		t.Errorf("planned-empty branch missing:\n%s", got)
	}
	if !strings.Contains(got, "`agg.filter`\n\nThese are not necessarily wrong") {
		t.Errorf("absent list missing or wrong:\n%s", got)
	}

	only := newFindings()
	only.add(DialectSQLite, "INSERT INTO t VALUES (1) ON CONFLICT DO NOTHING", []string{"insert.on_conflict"})
	got = gapReport(testStats(), only, testCatalog())
	if !strings.Contains(got, "_None._") {
		t.Errorf("implemented-empty branch missing:\n%s", got)
	}
	plannedOnly := &catalog.Catalog{Constructs: []catalog.Construct{
		{ID: "insert.on_conflict", Node: "OnConflict", Status: catalog.StatusPlanned},
	}}
	if got := gapReport(testStats(), only, plannedOnly); !strings.Contains(got, "_None: every implemented construct has corpus evidence._") {
		t.Errorf("absent-empty branch missing:\n%s", got)
	}

	none := newFindings()
	got = gapReport(testStats(), none, testCatalog())
	if !strings.Contains(got, "3 of 3 statements (100.0%)") {
		t.Errorf("fully unclassified corpus miscounted:\n%s", got)
	}
	empty := gapReport(&Stats{ByDialect: map[string]*DialectStats{}}, none, testCatalog())
	if !strings.Contains(empty, "0 of 0 statements (0.0%)") {
		t.Errorf("empty corpus miscounted:\n%s", empty)
	}
}

func TestReferenceDocument(t *testing.T) {
	f := newFindings()
	f.add(DialectPostgreSQL, "SELECT a | b FROM t", []string{"select.basic"})
	f.add(DialectSQLite, "INSERT INTO t VALUES (1) ON CONFLICT DO NOTHING", []string{"insert.on_conflict"})

	got := reference("42", f, testCatalog())
	for _, want := range []string{
		"42 statements across 2 constructs.",
		"## Planned constructs (backlog)",
		"### `insert.on_conflict`",
		"- status: `planned`",
		"- node: `OnConflict`",
		"- catalog dialects: postgresql, sqlite",
		"- corpus statements: 1",
		"```sql\nINSERT INTO t VALUES (1) ON CONFLICT DO NOTHING;\n```",
		"## Implemented constructs",
		"### `select.basic`",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("reference missing %q:\n%s", want, got)
		}
	}
	if strings.Index(got, "## Planned constructs (backlog)") > strings.Index(got, "## Implemented constructs") {
		t.Error("planned constructs must come before implemented ones")
	}
	if strings.Contains(got, "\n\n\n") {
		t.Errorf("reference has a stray blank line:\n%s", got)
	}
}

func TestReferenceSkipsUnknownConstructs(t *testing.T) {
	f := newFindings()
	f.add(DialectSQLite, "VACUUM", []string{"not.in.catalog"})
	got := reference("1", f, testCatalog())
	if strings.Contains(got, "not.in.catalog") {
		t.Errorf("unknown construct rendered:\n%s", got)
	}
}

func TestFirstSamplePrefersShortest(t *testing.T) {
	fd := &Finding{
		Construct: "select.basic",
		Counts:    map[string]int{DialectPostgreSQL: 2, DialectSQLite: 1},
		Samples: map[string][]string{
			DialectPostgreSQL: {"SELECT a_long_column_name FROM a_table", "SELECT 1"},
			DialectSQLite:     {"SELECT * FROM t"},
		},
	}
	if got := fd.firstSample(); got != "SELECT 1" {
		t.Fatalf("firstSample = %q", got)
	}
	if got := fd.dialects(); len(got) != 2 || got[0] != DialectPostgreSQL {
		t.Fatalf("dialects = %#v", got)
	}
}

func TestCellEscaping(t *testing.T) {
	if got := cell("a|b\nc"); got != `a\|b c` {
		t.Fatalf("cell = %q", got)
	}
	if got := codeCell("`x`"); got != "'x'" {
		t.Fatalf("codeCell backtick = %q", got)
	}
	long := strings.Repeat("x", maxCell+10)
	got := codeCell(long)
	if !strings.HasSuffix(got, "...") || len(got) != maxCell+3 {
		t.Fatalf("codeCell truncation = %q (%d bytes)", got, len(got))
	}
}
