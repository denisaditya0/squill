package sqlcorpus

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/internal/catalog"
)

func TestDialectsAndSuite(t *testing.T) {
	got := Dialects()
	want := []string{DialectPostgreSQL, DialectSQLite, DialectMySQL}
	if !slices.Equal(got, want) {
		t.Fatalf("Dialects() = %#v want %#v", got, want)
	}
	if _, ok := Suite("sqlite-test"); !ok {
		t.Fatal("sqlite-test suite not registered")
	}
	if _, ok := Suite("nope"); ok {
		t.Fatal("unknown suite reported as registered")
	}
}

func TestSelected(t *testing.T) {
	all, err := selected(nil)
	if err != nil || len(all) != len(Sources) {
		t.Fatalf("selected(nil) = %d, %v", len(all), err)
	}
	one, err := selected([]string{DialectSQLite})
	if err != nil || len(one) != 1 || one[0].Dialect != DialectSQLite {
		t.Fatalf("selected(sqlite) = %#v, %v", one, err)
	}
	defer func() {
		if recover() != nil {
			t.Fatal("unexpected panic")
		}
	}()
	if _, err := selected([]string{"db2"}); err == nil {
		t.Fatal("unknown dialect accepted")
	} else {
		var unknown *UnknownDialectError
		if !errors.As(err, &unknown) {
			t.Fatalf("error %T is not *UnknownDialectError", err)
		}
		if unknown.Dialect != "db2" || len(unknown.Known) != 3 {
			t.Fatalf("error payload = %#v", unknown)
		}
		if !strings.Contains(unknown.Error(), "db2") {
			t.Fatalf("message = %q", unknown.Error())
		}
	}
}

func TestDetectorsExistInCatalog(t *testing.T) {
	cat, err := catalog.Load("../..")
	if err != nil {
		t.Fatalf("load catalog: %v", err)
	}
	known := make(map[string]bool, len(cat.Constructs))
	for _, c := range cat.Constructs {
		known[c.ID] = true
	}
	seen := make(map[string]bool, len(detectors))
	for _, d := range detectors {
		if seen[d.construct] {
			t.Errorf("duplicate detector for %q", d.construct)
		}
		seen[d.construct] = true
		if !known[d.construct] {
			t.Errorf("detector %q is not a construct in catalog/constructs.json", d.construct)
		}
	}
}

func TestDetect(t *testing.T) {
	cases := []struct {
		stmt string
		want []string
	}{
		{
			"INSERT INTO t (a) VALUES (1) ON CONFLICT (a) DO UPDATE SET a = 2 RETURNING a",
			[]string{"insert.basic", "insert.returning", "insert.on_conflict"},
		},
		{
			"SELECT DISTINCT ON (a) a FROM t ORDER BY a, b DESC NULLS LAST",
			[]string{"select.basic", "select.distinct", "select.distinct_on", "select.order_by", "select.order_by.nulls"},
		},
		{
			"SELECT count(*) FILTER (WHERE x > 1) OVER (PARTITION BY y) FROM t",
			[]string{"select.basic", "agg.count", "agg.filter", "win.over"},
		},
		{
			"WITH RECURSIVE r AS (SELECT 1 UNION ALL SELECT 2) SELECT * FROM r",
			[]string{"setops.union", "setops.union_all", "cte.with", "cte.with_recursive"},
		},
		{
			"SELECT a FROM t FOR UPDATE OF t SKIP LOCKED",
			[]string{"select.basic", "select.locking.for_update", "select.locking.of", "select.locking.skip_locked"},
		},
		{
			"ALTER TABLE t ADD COLUMN c int GENERATED ALWAYS AS IDENTITY",
			[]string{"ddl.identity_columns", "ddl.alter_table"},
		},
		{
			"SELECT 1",
			[]string{"select.basic"},
		},
	}
	for _, c := range cases {
		got := detect(c.stmt)
		if !slices.Equal(got, c.want) {
			t.Errorf("detect(%q)\n got: %#v\nwant: %#v", c.stmt, got, c.want)
		}
	}
}

func TestShape(t *testing.T) {
	a := shape("SELECT * FROM t WHERE a = 1 AND b = 'x'")
	b := shape("SELECT * FROM t WHERE a = 2 AND b = 'y'")
	if a != b {
		t.Fatalf("shapes differ:\n%q\n%q", a, b)
	}
	if shape("SELECT * FROM t1") == shape("SELECT * FROM t2") {
		t.Fatal("table names must not collapse")
	}
	if got, want := shape("SELECT $$x$$"), "SELECT $$?$$"; got != want {
		t.Fatalf("dollar body: got %q want %q", got, want)
	}
}

func TestDedupe(t *testing.T) {
	seen := map[string]map[string]bool{}
	stmts := []string{"SELECT a", "SELECT b", "SELECT a"}
	kept, dropped := dedupe(DialectPostgreSQL, stmts, seen, 0)
	if !slices.Equal(kept, []string{"SELECT a", "SELECT b"}) || dropped != 1 {
		t.Fatalf("kept=%#v dropped=%d", kept, dropped)
	}
	kept, dropped = dedupe(DialectMySQL, []string{"SELECT c", "SELECT d"}, seen, 1)
	if !slices.Equal(kept, []string{"SELECT c"}) || dropped != 1 {
		t.Fatalf("cap: kept=%#v dropped=%d", kept, dropped)
	}
}

func TestCorpusName(t *testing.T) {
	if got, want := corpusName("postgresql-regress", "select_distinct_on.sql"), "postgresql-regress__select_distinct_on.sql"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got, want := corpusName("sqlite-test", "selectA.test"), "sqlite-test__selectA.sql"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	if got, want := corpusName("x", "a b+c.test"), "x__a_b_c.sql"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
