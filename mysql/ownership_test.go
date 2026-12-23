package mysql_test

import (
	"errors"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
)

func TestHelpersAreOwnedByMySQL(t *testing.T) {
	doc := squill.Raw("doc")
	owner := mysql.Default.Dialect().Name()

	helpers := []struct {
		name  string
		build func() squill.Expr
	}{
		{"mysql.JSONExtract", func() squill.Expr { return mysql.JSONExtract(doc, "$.a") }},
		{"mysql.JSONUnquote", func() squill.Expr { return mysql.JSONUnquote(doc) }},
		{"mysql.JSONContains", func() squill.Expr { return mysql.JSONContains(doc, `{"a":1}`) }},
		{"mysql.JSONOverlaps", func() squill.Expr { return mysql.JSONOverlaps(doc, squill.Raw("b")) }},
		{"mysql.JSONSet", func() squill.Expr { return mysql.JSONSet(doc, "$.a", int64(1)) }},
		{"mysql.RegexpMatch", func() squill.Expr { return mysql.RegexpMatch(doc, "^a") }},
		{"mysql.Now", func() squill.Expr { return mysql.Now() }},
		{"mysql.Ago", func() squill.Expr { return mysql.Ago(5, squill.IntervalMinute) }},
	}

	for _, h := range helpers {
		for _, d := range squill.BuiltinDialects() {
			q := squill.New(d).Select(h.build())
			sql, args, err := q.ToSQL()
			if d == squill.MySQL {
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
