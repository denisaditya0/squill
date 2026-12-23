package pg_test

import (
	"errors"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func TestHelpersAreOwnedByPostgres(t *testing.T) {
	tbl := squill.T("t")
	id := squill.NewField[int64](tbl, "id")
	doc := squill.Raw("payload")
	owner := pg.Default.Dialect().Name()

	helpers := []struct {
		name  string
		build func() squill.Expr
	}{
		{"pg.AnyOf", func() squill.Expr { return pg.AnyOf(id, []int64{1, 2}) }},
		{"pg.JSONGet", func() squill.Expr { return pg.JSONGet(doc, "k") }},
		{"pg.JSONGetText", func() squill.Expr { return pg.JSONGetText(doc, "k") }},
		{"pg.JSONGetIdx", func() squill.Expr { return pg.JSONGetIdx(doc, 0) }},
		{"pg.JSONPathGet", func() squill.Expr { return pg.JSONPathGet(doc, "{a}") }},
		{"pg.JSONPathGetText", func() squill.Expr { return pg.JSONPathGetText(doc, "{a}") }},
		{"pg.JSONContains", func() squill.Expr { return pg.JSONContains(doc, `{"a":1}`) }},
		{"pg.JSONPathExists", func() squill.Expr { return pg.JSONPathExists(doc, "k") }},
		{"pg.RegexMatch", func() squill.Expr { return pg.RegexMatch(doc, "^a") }},
		{"pg.RegexIMatch", func() squill.Expr { return pg.RegexIMatch(doc, "^a") }},
		{"pg.RegexNotMatch", func() squill.Expr { return pg.RegexNotMatch(doc, "^a") }},
		{"pg.RegexNotIMatch", func() squill.Expr { return pg.RegexNotIMatch(doc, "^a") }},
		{"pg.TextSearchMatch", func() squill.Expr { return pg.TextSearchMatch(doc, "fat") }},
		{"pg.ArrayContains", func() squill.Expr { return pg.ArrayContains(doc, squill.Raw("b")) }},
		{"pg.ArrayContainedBy", func() squill.Expr { return pg.ArrayContainedBy(doc, squill.Raw("b")) }},
		{"pg.ArrayOverlaps", func() squill.Expr { return pg.ArrayOverlaps(doc, squill.Raw("b")) }},
		{"pg.Now", func() squill.Expr { return pg.Now() }},
		{"pg.ClockTimestamp", func() squill.Expr { return pg.ClockTimestamp() }},
		{"pg.StatementTimestamp", func() squill.Expr { return pg.StatementTimestamp() }},
		{"pg.LocalTimestamp", func() squill.Expr { return pg.LocalTimestamp() }},
		{"pg.Ago", func() squill.Expr { return pg.Ago(5, squill.IntervalMinute) }},
		{"pg.WasInserted", func() squill.Expr { return pg.WasInserted() }},
		{"pg.ToChar", func() squill.Expr { return pg.ToChar(doc, "YYYY-MM-DD") }},
		{"pg.JSONBArrayElementsText", func() squill.Expr { return pg.JSONBArrayElementsText(doc) }},
		{"pg.Concat", func() squill.Expr { return pg.Concat("a", doc) }},
		{"pg.GenRandomUUID", func() squill.Expr { return pg.GenRandomUUID() }},
	}

	for _, h := range helpers {
		for _, d := range squill.BuiltinDialects() {
			q := squill.New(d).Select(h.build())
			sql, args, err := q.ToSQL()
			if d == squill.Postgres {
				if err != nil {
					t.Errorf("%s on %s: %v", h.name, d.Name(), err)
				} else if sql == "" {
					t.Errorf("%s on %s rendered empty SQL", h.name, d.Name())
				}
				continue
			}
			var de *squill.DialectMismatchError
			if !errors.As(err, &de) {
				t.Errorf("%s on %s: err = %v, want *DialectMismatchError", h.name, d.Name(), err)
				continue
			}
			if de.Helper != h.name || de.Owner != owner || de.Dialect != d.Name() {
				t.Errorf("%s on %s: mismatch = %+v", h.name, d.Name(), de)
			}
			if sql != "" || args != nil {
				t.Errorf("%s on %s leaked sql %q args %#v", h.name, d.Name(), sql, args)
			}
		}
	}
}
