package squill_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

// External Dialect wrappers cannot use squill's unexported fast paths, so
// rendering falls back through the exported Dialect interface and still stays
// correct (or fails closed for identity-bound features).
func TestExternalDialectFallbackPaths(t *testing.T) {
	ext := squill.New(externalDialect{squill.Postgres})

	p := squill.Param(int64(5))
	check(t, "external placeholder reuse fallback",
		ext.Select(usersID).From(users).Where(usersID.EqExpr(p), usersID.GtExpr(p)),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = $1 AND "users"."id" > $1`,
		[]any{int64(5)})

	check(t, "external in-list fallback",
		ext.Select(usersID).From(users).Where(usersID.In(int64(1), int64(2))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN ($1, $2)`,
		[]any{int64(1), int64(2)})

	raw, err := ext.Select(usersID).From(users).ToRawSQL()
	if err != nil {
		t.Fatalf("external ToRawSQL without values: %v", err)
	}
	if raw != `SELECT "users"."id" FROM "users"` {
		t.Errorf("external ToRawSQL = %q", raw)
	}

	// The wrapper forwards Supports but not the optional ties paginator.
	oracleExt := squill.New(externalDialect{squill.Oracle12})
	checkErr(t, "external with ties has no paginator",
		oracleExt.Select(usersID).From(users).
			OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		squill.FeatureFetchWithTies)
}

func TestOwnedExternalDialectFailsClosed(t *testing.T) {
	var de *squill.DialectMismatchError

	extOwner := externalDialect{squill.Postgres}
	ownedByExt := squill.Owned(extOwner, "ext.Raw", squill.Raw("1"))
	_, _, err := squill.New(extOwner).Select(ownedByExt).ToSQL()
	if !errors.As(err, &de) {
		t.Fatalf("external owner: err = %T %v, want *DialectMismatchError", err, err)
	}

	pgOwned := squill.Owned(squill.Postgres, "pg.Raw", squill.Raw("1"))
	_, _, err = squill.New(externalDialect{squill.Postgres}).Select(pgOwned).ToSQL()
	if !errors.As(err, &de) {
		t.Fatalf("built-in owner through external wrapper: err = %T %v, want *DialectMismatchError", err, err)
	}
}

func TestNestedStatementDifferentExternalTypesFailClosed(t *testing.T) {
	outer := squill.New(bracketDialect{squill.Postgres})
	inner := squill.New(externalDialect{squill.Postgres})
	sub := inner.Select(ordersID).From(orders)
	_, _, err := outer.Select(usersID).From(users).Where(usersID.InQuery(sub)).ToSQL()
	var de *squill.DialectMismatchError
	if !errors.As(err, &de) {
		t.Fatalf("err = %T %v, want *DialectMismatchError", err, err)
	}
	if de.Helper != "nested statement" {
		t.Errorf("Helper = %q, want nested statement", de.Helper)
	}
}

func TestDDLOrConditionBoundValueFailsClosed(t *testing.T) {
	q := squill.New(squill.Postgres).CreateIndex("idx_active").
		On("users").Columns("id").
		Where(squill.Or(usersActive.Eq(true), usersName.Eq("a")), squill.Raw("1 = 1"))
	expectErrContains(t, "parenthesized DDL condition bind", q,
		"DDL expression cannot contain bound parameters")
}

func TestZeroValueBuilderAsSubqueryFailsClosed(t *testing.T) {
	q := squill.New(squill.Postgres).Select(usersID).From(users).
		Where(usersID.InQuery(&squill.SelectBuilder{}))
	expectErrContains(t, "zero-value subquery builder", q, "builder has no dialect")
}

func TestPaginationErrorPaths(t *testing.T) {
	// An error inside the paginated core propagates unchanged.
	q := squill.New(squill.Postgres).Select(usersID).From(users).
		Distinct().DistinctOn(usersID).Limit(1)
	expectErrContains(t, "pagination core error", q, "cannot combine Distinct")

	// A dialect paginator returning an error fails the statement.
	d, err := squill.NewDialect("failpag").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(func(string, *uint64, *uint64) (string, error) {
			return "", errors.New("pagination boom")
		}).
		Features(customFeatures(nil)).
		Build()
	if err != nil {
		t.Fatalf("build failpag dialect: %v", err)
	}
	_, _, err = squill.New(d).Select(usersID).From(users).Limit(1).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "pagination boom") {
		t.Fatalf("pagination compile error = %v, want pagination boom", err)
	}
}
