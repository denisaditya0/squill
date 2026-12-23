package squill_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func TestOwnedDelegatesForOwnerAndFailsClosedOtherwise(t *testing.T) {
	// Owned is the constructor the dialect packages use.
	owned := squill.Owned(squill.Postgres, "pg.Now", squill.Func[int64]("now"))
	check(t, "owned ok", squill.New(squill.Postgres).Select(owned), "SELECT now()", nil)

	_, _, err := squill.New(squill.MySQL).Select(owned).ToSQL()
	var de *squill.DialectMismatchError
	if !errors.As(err, &de) {
		t.Fatalf("wrong factory: err = %v, want *DialectMismatchError", err)
	}
	if de.Helper != "pg.Now" || de.Owner != "postgresql" || de.Dialect != "mysql" {
		t.Errorf("mismatch = %+v", de)
	}
	for _, want := range []string{"pg.Now", "postgresql", "mysql"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}

// Oracle 12c and 11g are one package family: either factory may render an
// oracle-owned helper.
func TestOwnedMatchesOracleFamily(t *testing.T) {
	owned := squill.Owned(squill.Oracle12, "oracle.Now", squill.Keyword[int64]("SYSTIMESTAMP"))
	for _, d := range []squill.Dialect{squill.Oracle12, squill.Oracle11} {
		if _, _, err := squill.New(d).Select(owned).ToSQL(); err != nil {
			t.Errorf("oracle family %s: %v", d.Name(), err)
		}
	}
	if _, _, err := squill.New(squill.Postgres).Select(owned).ToSQL(); err == nil {
		t.Error("oracle-owned helper rendered for postgres")
	}
}

// A custom dialect built with NewDialect matches only itself; it never claims a
// built-in helper, and a built-in factory never claims a custom owner.
func TestOwnedCustomDialectIsIsolated(t *testing.T) {
	d := customDialect(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureILike: squill.SupportNative,
	})
	// Built-in helper through the custom factory fails closed.
	pgOwned := squill.Owned(squill.Postgres, "pg.Now", squill.Func[int64]("now"))
	if _, _, err := squill.New(d).Select(pgOwned).ToSQL(); err == nil {
		t.Error("pg-owned helper rendered for a custom dialect")
	}
	// A custom owner works with its own instance and not with another one.
	customOwned := squill.Owned(d, "custom.Flag", squill.Raw("1"))
	other := customDialect(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureILike: squill.SupportNative,
	})
	if _, _, err := squill.New(d).Select(customOwned).ToSQL(); err != nil {
		t.Errorf("custom owner through its own factory: %v", err)
	}
	if _, _, err := squill.New(other).Select(customOwned).ToSQL(); err == nil {
		t.Error("custom owner matched a different dialect instance")
	}
	if _, _, err := squill.New(squill.Postgres).Select(customOwned).ToSQL(); err == nil {
		t.Error("custom owner rendered for postgres")
	}
}

func TestOwnedRejectsInvalidArguments(t *testing.T) {
	e := squill.Owned(squill.Postgres, "pg.X", squill.Raw("1"))
	bad := []struct {
		name string
		expr squill.Expr
		want string
	}{
		{"nil owner", squill.Owned(nil, "x", e), "owner dialect"},
		{"empty helper", squill.Owned(squill.Postgres, "", e), "helper name"},
		{"nil expr", squill.Owned(squill.Postgres, "x", nil), "expression"},
	}
	for _, tc := range bad {
		_, _, err := pg.Default.Select(tc.expr).ToSQL()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want substring %q", tc.name, err, tc.want)
		}
	}
}
