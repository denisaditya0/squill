package sqlite_test

import (
	"errors"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/sqlite"
)

func TestHelpersAreOwnedBySQLite(t *testing.T) {
	doc := squill.Raw("doc")
	owner := sqlite.Default.Dialect().Name()

	helpers := []struct {
		name  string
		build func() squill.Expr
	}{
		{"sqlite.JSONExtract", func() squill.Expr { return sqlite.JSONExtract(doc, "$.a") }},
		{"sqlite.JSONSet", func() squill.Expr { return sqlite.JSONSet(doc, "$.a", int64(1)) }},
		{"sqlite.JSONType", func() squill.Expr { return sqlite.JSONType(doc) }},
		{"sqlite.JSONValid", func() squill.Expr { return sqlite.JSONValid(doc) }},
		{"sqlite.Now", func() squill.Expr { return sqlite.Now() }},
		{"sqlite.Ago", func() squill.Expr { return sqlite.Ago(5, squill.IntervalMinute) }},
	}

	for _, h := range helpers {
		for _, d := range squill.BuiltinDialects() {
			q := squill.New(d).Select(h.build())
			sql, args, err := q.ToSQL()
			if d == squill.SQLite {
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
