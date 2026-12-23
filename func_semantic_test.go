package squill_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
)

func TestLeastSemanticsAndMatrix(t *testing.T) {
	pgDB := squill.New(squill.Postgres)
	check(t, "least pg sql",
		pgDB.Select(squill.Least(usersID, squill.Val(int64(0)), squill.Null[int64]())).From(users),
		`SELECT LEAST("users"."id", $1, NULL) FROM "users"`, []any{int64(0)})

	for _, f := range factories() {
		cell := squill.FunctionSupport(f.db.Dialect(), squill.FunctionLeast)
		if f.name == "postgres" {
			if cell.Level != squill.SupportNative || cell.Name != "LEAST" {
				t.Errorf("postgres least cell = %+v, want native LEAST", cell)
			}
			continue
		}
		if cell.Level != squill.SupportNone || cell.Reason == "" || cell.Alternate == "" {
			t.Errorf("%s least cell = %+v, want unsupported gap entry", f.name, cell)
			continue
		}
		sql, args, err := f.db.Select(squill.Least(usersID, squill.Val(int64(0)))).From(users).ToSQL()
		if err == nil {
			t.Errorf("%s least rendered SQL %q args %#v, want error", f.name, sql, args)
			continue
		}
		var ue *squill.UnsupportedFunctionError
		if !errors.As(err, &ue) || ue.Function != squill.FunctionLeast || ue.Dialect != f.db.Dialect().Name() {
			t.Errorf("%s least error = %v, want UnsupportedFunctionError{least,%s}", f.name, err, f.db.Dialect().Name())
		}
		if !strings.Contains(ue.Reason, "NULL") {
			t.Errorf("%s least gap reason = %q, want NULL semantics explanation", f.name, ue.Reason)
		}
		if sql != "" || args != nil {
			t.Errorf("%s least failed render produced SQL %q args %#v", f.name, sql, args)
		}
	}

	for name, q := range map[string]query{
		"no values":    pgDB.Select(squill.Least[int64]()),
		"single value": pgDB.Select(squill.Least(usersID)),
		"single bound": pgDB.Select(squill.Least(squill.Val(int64(1)))),
	} {
		_, _, err := q.ToSQL()
		if err == nil || !strings.Contains(err.Error(), "at least two values") {
			t.Errorf("Least %s: error = %v, want at-least-two-values error", name, err)
		}
	}
}

func TestDateTruncSemanticsAndMatrix(t *testing.T) {
	pgDB := squill.New(squill.Postgres)
	createdAt := squill.NewField[time.Time](orders, "created_at")
	units := []struct {
		unit squill.DateUnit
		name string
	}{
		{squill.DateYear, "year"},
		{squill.DateQuarter, "quarter"},
		{squill.DateMonth, "month"},
		{squill.DateWeek, "week"},
		{squill.DateDay, "day"},
		{squill.DateHour, "hour"},
		{squill.DateMinute, "minute"},
		{squill.DateSecond, "second"},
	}
	for _, u := range units {
		check(t, "pg date_trunc "+u.name,
			pgDB.Select(squill.DateTrunc(u.unit, createdAt)).From(orders),
			`SELECT date_trunc('`+u.name+`', "orders"."created_at") FROM "orders"`, nil)
	}

	for _, f := range factories() {
		cell := squill.FunctionSupport(f.db.Dialect(), squill.FunctionDateTrunc)
		if f.name == "postgres" {
			if cell.Level != squill.SupportNative || cell.Name != "date_trunc" {
				t.Errorf("postgres date_trunc cell = %+v, want native date_trunc", cell)
			}
			continue
		}
		if cell.Level != squill.SupportNone || cell.Reason == "" || cell.Alternate == "" {
			t.Errorf("%s date_trunc cell = %+v, want unsupported gap entry", f.name, cell)
			continue
		}
		sql, args, err := f.db.Select(squill.DateTrunc(squill.DateDay, createdAt)).From(orders).ToSQL()
		if err == nil {
			t.Errorf("%s date_trunc rendered SQL %q args %#v, want error", f.name, sql, args)
			continue
		}
		var ue *squill.UnsupportedFunctionError
		if !errors.As(err, &ue) || ue.Function != squill.FunctionDateTrunc || ue.Dialect != f.db.Dialect().Name() {
			t.Errorf("%s date_trunc error = %v, want UnsupportedFunctionError{date_trunc,%s}", f.name, err, f.db.Dialect().Name())
		}
		if sql != "" || args != nil {
			t.Errorf("%s date_trunc failed render produced SQL %q args %#v", f.name, sql, args)
		}
	}

	// An unknown unit fails closed everywhere, including dialects whose cell is
	// unsupported, because the helper rejects the code-level unit first.
	for _, f := range factories() {
		_, _, err := f.db.Select(squill.DateTrunc(squill.DateUnit("century"), createdAt)).From(orders).ToSQL()
		if err == nil || !strings.Contains(err.Error(), "unknown unit") {
			t.Errorf("%s unknown unit error = %v, want unknown-unit error", f.name, err)
		}
	}

	// Custom dialect without a cell fails closed too (name-only cells cannot
	// express the unit grammar).
	custom := squill.New(customDialect(t, nil))
	_, _, err := custom.Select(squill.DateTrunc(squill.DateDay, createdAt)).From(orders).ToSQL()
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) || ue.Function != squill.FunctionDateTrunc {
		t.Errorf("custom dialect date_trunc error = %v, want UnsupportedFunctionError", err)
	}
}
