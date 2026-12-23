package oracle_test

import (
	"errors"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/oracle"
)

func TestHelpersAreOwnedByOracle(t *testing.T) {
	val := squill.Raw("v")
	owner := oracle.Default.Dialect().Name()

	helpers := []struct {
		name  string
		build func() squill.Expr
	}{
		{"oracle.ToDate", func() squill.Expr { return oracle.ToDate(val, "YYYY-MM-DD") }},
		{"oracle.ToChar", func() squill.Expr { return oracle.ToChar(val, "YYYY-MM-DD") }},
		{"oracle.RegexpLike", func() squill.Expr { return oracle.RegexpLike(val, "^a") }},
		{"oracle.JSONValue", func() squill.Expr { return oracle.JSONValue(val, "$.a") }},
		{"oracle.JSONQuery", func() squill.Expr { return oracle.JSONQuery(val, "$.a") }},
		{"oracle.Now", func() squill.Expr { return oracle.Now() }},
		{"oracle.Ago", func() squill.Expr { return oracle.Ago(5, squill.IntervalMinute) }},
	}

	for _, h := range helpers {
		for _, d := range squill.BuiltinDialects() {
			q := squill.New(d).Select(h.build())
			sql, args, err := q.ToSQL()
			// The oracle package serves both Oracle 12c and 11g (same family).
			if d == squill.Oracle12 || d == squill.Oracle11 {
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
