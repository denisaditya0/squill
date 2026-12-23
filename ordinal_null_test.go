package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

func TestOrdinalGroupByPerDialect(t *testing.T) {
	for _, f := range factories() {
		q := f.db.Select(usersName, squill.CountStar()).From(users).
			GroupBy(squill.Ordinal(1))
		if strings.HasPrefix(f.name, "oracle") {
			// Oracle reads a numeric GROUP BY literal as a constant, not a
			// position: fail closed instead of grouping by a constant.
			checkErr(t, f.name+" group by ordinal", q, squill.FeatureGroupByOrdinal)
			continue
		}
		sql, args, err := q.ToSQL()
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		if !strings.Contains(sql, "GROUP BY 1") || len(args) != 0 {
			t.Errorf("%s: GROUP BY ordinal rendered %q args %#v", f.name, sql, args)
		}
	}
}

func TestOrdinalOrderByAllDialects(t *testing.T) {
	for _, f := range factories() {
		sql, args, err := f.db.Select(usersName, usersID).From(users).
			OrderBy(squill.Desc(squill.Ordinal(2))).ToSQL()
		if err != nil {
			t.Fatalf("%s: %v", f.name, err)
		}
		if !strings.Contains(sql, "ORDER BY 2 DESC") || len(args) != 0 {
			t.Errorf("%s: ORDER BY ordinal rendered %q args %#v", f.name, sql, args)
		}
	}
}

func TestOrdinalInvalidFailsClosed(t *testing.T) {
	for _, n := range []int{0, -3} {
		q := squill.New(squill.Postgres).Select(usersID).From(users).OrderBy(squill.Ordinal(n))
		expectErrContains(t, "ordinal", q, "1-based")
	}
}

func TestNullLiteral(t *testing.T) {
	pg := squill.New(squill.Postgres)
	check(t, "null projection", pg.Select(squill.Null[any]()), "SELECT NULL", nil)

	// ElseNull appends no argument; a bound nil (Else(nil)) does.
	caseNull := pg.Select(squill.NewCase[string](nil).
		When(usersActive.Eq(true), "yes").
		ElseNull()).From(users)
	sql, args, err := caseNull.ToSQL()
	if err != nil {
		t.Fatalf("case null: %v", err)
	}
	if !strings.Contains(sql, "ELSE NULL END") {
		t.Errorf("ELSE NULL not rendered: %s", sql)
	}
	if len(args) != 2 {
		t.Errorf("ElseNull args = %d, want 2 (condition, THEN); NULL must not bind", len(args))
	}

	bound := pg.Select(squill.NewCase[string](nil).
		When(usersActive.Eq(true), "yes").
		Else(nil)).From(users)
	if _, boundArgs, err := bound.ToSQL(); err != nil {
		t.Fatalf("case bound nil: %v", err)
	} else if len(boundArgs) != 3 {
		t.Errorf("bound nil args = %d, want 3 (condition, THEN, ELSE nil)", len(boundArgs))
	}

	check(t, "coalesce null", pg.Select(squill.Coalesce(squill.Null[string](), "n/a")),
		`SELECT COALESCE(NULL, $1)`, []any{"n/a"})
}
