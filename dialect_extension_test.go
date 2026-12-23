package squill_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func deriveDialect(t *testing.T, base squill.Dialect, cells map[squill.Function]squill.FunctionCell) squill.Dialect {
	t.Helper()
	b := squill.DeriveDialect(base)
	if cells != nil {
		b = b.Functions(cells)
	}
	d, err := b.Build()
	if err != nil {
		t.Fatalf("derive dialect: %v", err)
	}
	return d
}

func TestDeriveDialectInheritsBase(t *testing.T) {
	cells := map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	}
	ext := deriveDialect(t, squill.Postgres, cells)
	// Mutating the caller's map after Build must not change the derived dialect.
	cells["greatest"] = squill.FunctionCell{Level: squill.SupportNative, Name: "HACKED"}
	cells["later"] = squill.FunctionCell{Level: squill.SupportNative, Name: "LATER"}

	if got, want := ext.Name(), squill.Postgres.Name(); got != want {
		t.Errorf("derived Name() = %q, want %q", got, want)
	}
	if got, want := ext.Quote(`a"b`), squill.Postgres.Quote(`a"b`); got != want {
		t.Errorf("derived Quote = %q, want %q", got, want)
	}
	if got, want := ext.Placeholder(3), squill.Postgres.Placeholder(3); got != want {
		t.Errorf("derived Placeholder(3) = %q, want %q", got, want)
	}
	for _, f := range squill.AllFeatures {
		if got, want := ext.Support(f), squill.Postgres.Support(f); got != want {
			t.Errorf("derived Support(%s) = %v, want %v", f, got, want)
		}
	}
	for _, fn := range squill.AllFunctions {
		if got, want := squill.FunctionSupport(ext, fn), squill.FunctionSupport(squill.Postgres, fn); got != want {
			t.Errorf("derived FunctionSupport(%s) = %+v, want inherited %+v", fn, got, want)
		}
	}
	if got := squill.FunctionSupport(ext, "greatest"); got.Level != squill.SupportNative || got.Name != "GREATEST" {
		t.Errorf("derived greatest cell = %+v, want native GREATEST (mutated caller map ignored)", got)
	}
	if got := squill.FunctionSupport(ext, "later"); got.Level != squill.SupportNone || !strings.Contains(got.Reason, "unknown function") {
		t.Errorf("derived later cell = %+v, want unknown/unadded", got)
	}
	// The base and the built-in matrix are unchanged by user data.
	if got := squill.FunctionSupport(squill.Postgres, "greatest"); got.Level != squill.SupportNone || !strings.Contains(got.Reason, "unknown function") {
		t.Errorf("base greatest cell = %+v, want unknown", got)
	}
	for _, fn := range squill.AllFunctions {
		if fn == squill.Function("greatest") {
			t.Fatal("user-defined function id entered AllFunctions")
		}
	}

	db := squill.New(ext)
	check(t, "derived pg query",
		db.Select(usersID).From(users).Where(usersID.Eq(int64(7))).Limit(5),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = $1 LIMIT 5`, []any{int64(7)})
	gotDDL, _, err := db.CreateTable("t").Column("x", squill.Int32).ToSQL()
	if err != nil {
		t.Fatalf("derived DDL: %v", err)
	}
	wantDDL, _, err := pg.Default.CreateTable("t").Column("x", squill.Int32).ToSQL()
	if err != nil {
		t.Fatalf("base DDL: %v", err)
	}
	if gotDDL != wantDDL {
		t.Errorf("derived DDL = %q, want inherited types %q", gotDDL, wantDDL)
	}
}

func TestDerivedInstancesAndCustomBase(t *testing.T) {
	ext1 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	ext2 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST2"},
	})
	score := squill.NewUnqualifiedField[int64]("score")
	tbl := squill.T("scores")
	check(t, "derived instance 1",
		squill.New(ext1).Select(squill.SemanticFunc[int64]("greatest", score, int64(1))).From(tbl),
		`SELECT GREATEST("score", $1) FROM "scores"`, []any{int64(1)})
	check(t, "derived instance 2",
		squill.New(ext2).Select(squill.SemanticFunc[int64]("greatest", score, int64(1))).From(tbl),
		`SELECT GREATEST2("score", $1) FROM "scores"`, []any{int64(1)})
	if _, _, err := pg.Default.Select(squill.SemanticFunc[int64]("greatest", score, int64(1))).From(tbl).ToSQL(); err == nil {
		t.Error("base PostgreSQL rendered a user-defined function cell")
	}

	// Re-derivation is rejected; declare all cells in one Functions map.
	if _, err := squill.DeriveDialect(ext1).Functions(map[squill.Function]squill.FunctionCell{
		"other": {Level: squill.SupportNone, Reason: "gap"},
	}).Build(); err == nil || !strings.Contains(err.Error(), "already-derived") {
		t.Errorf("re-derivation error = %v, want already-derived rejection", err)
	}
	if _, err := squill.DeriveDialect(nil).Build(); err == nil || !strings.Contains(err.Error(), "requires a base dialect") {
		t.Errorf("nil base error = %v, want requires a base dialect", err)
	}
	if _, err := squill.DeriveDialect(wrappedDialect{Dialect: squill.Postgres}).Build(); err == nil || !strings.Contains(err.Error(), "built-in or NewDialect") {
		t.Errorf("external base error = %v, want built-in or NewDialect rejection", err)
	}

	// A NewDialect custom dialect can be used as base for overlaying cells.
	base, err := squill.NewDialect("custombase").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(simplePagination).
		Features(customFeatures(nil)).
		Functions(map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportNone, Reason: "base gap", Alternate: "base alternate"},
		}).
		Build()
	if err != nil {
		t.Fatalf("build custom base: %v", err)
	}
	ext := deriveDialect(t, base, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	if got, want := ext.Quote("users"), bracketQuote("users"); got != want {
		t.Errorf("derived custom Quote = %q, want %q", got, want)
	}
	if got, want := ext.Placeholder(2), atP(2); got != want {
		t.Errorf("derived custom Placeholder(2) = %q, want %q", got, want)
	}
	// Own cell first, then inherited base cell, then portable fallback.
	if got := squill.FunctionSupport(ext, "greatest"); got.Level != squill.SupportNative || got.Name != "GREATEST" {
		t.Errorf("derived custom own cell = %+v, want GREATEST", got)
	}
	if got := squill.FunctionSupport(ext, squill.FunctionLower); got.Level != squill.SupportNone || got.Reason != "base gap" || got.Alternate != "base alternate" {
		t.Errorf("derived custom inherited base cell = %+v, want base gap", got)
	}
	if got := squill.FunctionSupport(ext, squill.FunctionCoalesce); got.Level != squill.SupportNative || got.Name != "COALESCE" {
		t.Errorf("derived custom fallback cell = %+v, want native COALESCE", got)
	}
	if got := squill.FunctionSupport(base, "greatest"); got.Level != squill.SupportNone || !strings.Contains(got.Reason, "unknown function") {
		t.Errorf("custom base greatest cell = %+v, want unknown (base unchanged)", got)
	}

	extDB := squill.New(ext)
	check(t, "derived custom render",
		extDB.Select(squill.SemanticFunc[int64]("greatest", score, int64(1))).From(tbl),
		`SELECT GREATEST([score], @p1) FROM [scores]`, []any{int64(1)})
	_, _, err = extDB.Select(squill.Lower(usersName)).From(users).ToSQL()
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) || ue.Function != squill.FunctionLower || ue.Reason != "base gap" || ue.Alternate != "base alternate" {
		t.Errorf("derived custom inherited gap error = %v, want UnsupportedFunctionError with base gap", err)
	}
}

func TestDeriveDialectValidation(t *testing.T) {
	cases := []struct {
		name  string
		cells map[squill.Function]squill.FunctionCell
		want  string
	}{
		{"nil map", nil, "Functions map is nil"},
		{"empty function id", map[squill.Function]squill.FunctionCell{
			"": {Level: squill.SupportNone},
		}, "invalid function id"},
		{"invalid function id", map[squill.Function]squill.FunctionCell{
			squill.Function("bad id"): {Level: squill.SupportNative, Name: "BAD"},
		}, "invalid function id"},
		{"native missing name", map[squill.Function]squill.FunctionCell{
			squill.Function("greatest"): {Level: squill.SupportNative},
		}, "requires a valid SQL name"},
		{"native invalid name", map[squill.Function]squill.FunctionCell{
			squill.Function("greatest"): {Level: squill.SupportNative, Name: "bad name"},
		}, "requires a valid SQL name"},
		{"none invalid name", map[squill.Function]squill.FunctionCell{
			squill.Function("greatest"): {Level: squill.SupportNone, Name: "bad name"},
		}, "invalid SQL name"},
		{"emulated rejected", map[squill.Function]squill.FunctionCell{
			squill.Function("greatest"): {Level: squill.SupportEmulated},
		}, "SupportEmulated"},
		{"invalid level", map[squill.Function]squill.FunctionCell{
			squill.Function("greatest"): {Level: squill.SupportLevel(42)},
		}, "invalid support level"},
		{"dialect-only id rejected", map[squill.Function]squill.FunctionCell{
			squill.FunctionToChar: {Level: squill.SupportNative, Name: "to_char"},
		}, "dialect-only"},
		{"grammar-bound id rejected", map[squill.Function]squill.FunctionCell{
			squill.FunctionDateTrunc: {Level: squill.SupportNative, Name: "date_trunc"},
		}, "requires dialect grammar"},
	}
	for _, tc := range cases {
		_, err := squill.DeriveDialect(squill.Postgres).Functions(tc.cells).Build()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want substring %q", tc.name, err, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), "derived dialect") {
			t.Errorf("%s: error = %q, want derived dialect label", tc.name, err)
		}
	}

	if _, err := squill.DeriveDialect(squill.Postgres).Functions(map[squill.Function]squill.FunctionCell{
		"greatest_gap": {Level: squill.SupportNone, Reason: "no equivalent", Alternate: "use CASE"},
	}).Build(); err != nil {
		t.Errorf("valid user-defined SupportNone cell: %v", err)
	}
}

func TestSemanticFuncUserDefined(t *testing.T) {
	ext := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	db := squill.New(ext)
	greatest := func(vals ...squill.Value[int64]) squill.Value[int64] {
		args := make([]any, len(vals))
		for i, v := range vals {
			args[i] = v
		}
		return squill.SemanticFunc[int64]("greatest", args...)
	}
	score := squill.NewUnqualifiedField[int64]("score")
	tbl := squill.T("scores")

	check(t, "greatest fixture",
		db.Select(greatest(score, squill.Val(int64(10)))).From(tbl),
		`SELECT GREATEST("score", $1) FROM "scores"`, []any{int64(10)})
	check(t, "semantic direct non-Expr arg binds",
		db.Select(squill.SemanticFunc[int64]("greatest", score, int64(10))).From(tbl),
		`SELECT GREATEST("score", $1) FROM "scores"`, []any{int64(10)})

	// Nested queries keep placeholder numbering; a shared Param reuses its
	// placeholder on a numbered dialect.
	p := squill.Param[int64](9)
	sub := db.Select(squill.Max(ordersTotal)).From(orders).Where(ordersTotal.Gt(int64(50)))
	check(t, "greatest nested shared bind",
		db.Select(greatest(score, p)).From(tbl).
			Where(score.EqField(p), score.InQuery(sub)),
		`SELECT GREATEST("score", $1) FROM "scores" WHERE "score" = $1 AND "score" IN (SELECT MAX("orders"."total") FROM "orders" WHERE "orders"."total" > $2)`,
		[]any{int64(9), int64(50)})

	// Plain built-in dialects have no cell for the user-defined id.
	for _, f := range factories() {
		sql, args, err := f.db.Select(greatest(score, squill.Val(int64(1)))).From(tbl).ToSQL()
		var ue *squill.UnsupportedFunctionError
		if !errors.As(err, &ue) || ue.Function != squill.Function("greatest") || ue.Dialect != f.db.Dialect().Name() || !strings.Contains(ue.Reason, "unknown function") {
			t.Errorf("%s greatest error = %v, want UnsupportedFunctionError unknown function", f.name, err)
			continue
		}
		if sql != "" || args != nil {
			t.Errorf("%s failed render produced SQL %q args %#v", f.name, sql, args)
		}
	}

	// A SupportNone cell carries the gap reason and alternate hint.
	gapExt := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNone, Reason: "GREATEST NULL semantics differ", Alternate: "write an explicit CASE"},
	})
	if got := squill.FunctionSupport(gapExt, "greatest"); got.Level != squill.SupportNone || got.Reason != "GREATEST NULL semantics differ" || got.Alternate != "write an explicit CASE" {
		t.Errorf("gap FunctionSupport = %+v", got)
	}
	sql, args, err := squill.New(gapExt).Select(greatest(score, squill.Val(int64(1)))).From(tbl).ToSQL()
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) || ue.Function != squill.Function("greatest") || ue.Reason != "GREATEST NULL semantics differ" || ue.Alternate != "write an explicit CASE" {
		t.Errorf("gap render error = %v, want UnsupportedFunctionError with reason/alternate", err)
	}
	if sql != "" || args != nil {
		t.Errorf("gap failed render produced SQL %q args %#v", sql, args)
	}
}

func TestDerivedDialectOwnership(t *testing.T) {
	ext1 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	ext2 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	db1, db2 := squill.New(ext1), squill.New(ext2)

	// Built-in family helpers still render through a derived dialect.
	check(t, "pg built-in helper on derived",
		db1.Select(pg.Now()).From(users),
		`SELECT now() FROM "users"`, nil)

	score := squill.NewUnqualifiedField[int64]("score")
	tbl := squill.T("scores")
	owned := squill.Owned(ext1, "myh.Greatest", squill.SemanticFunc[int64]("greatest", score, int64(1)))
	check(t, "ext1-owned helper on ext1",
		db1.Select(owned).From(tbl),
		`SELECT GREATEST("score", $1) FROM "scores"`, []any{int64(1)})
	for _, tc := range []struct {
		name string
		db   *squill.DB
	}{
		{"base factory", pg.Default},
		{"other derived instance", db2},
	} {
		sql, args, err := tc.db.Select(owned).From(tbl).ToSQL()
		var de *squill.DialectMismatchError
		if !errors.As(err, &de) || de.Helper != "myh.Greatest" {
			t.Errorf("%s: error = %v, want DialectMismatchError for myh.Greatest", tc.name, err)
			continue
		}
		if sql != "" || args != nil {
			t.Errorf("%s: failed render produced SQL %q args %#v", tc.name, sql, args)
		}
	}

	// A base built-in owner matches the base and derived PostgreSQL instances.
	baseOwned := squill.Owned(squill.Postgres, "pg.Now", squill.Func[int64]("now"))
	check(t, "built-in owner on base", pg.Default.Select(baseOwned), `SELECT now()`, nil)
	check(t, "built-in owner on derived", db1.Select(baseOwned), `SELECT now()`, nil)

	// Custom NewDialect base and its derived copy have separate identities.
	base, err := squill.NewDialect("custombase").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(simplePagination).
		Features(customFeatures(nil)).
		Build()
	if err != nil {
		t.Fatalf("build custom base: %v", err)
	}
	extC := deriveDialect(t, base, nil)
	customBaseOwned := squill.Owned(base, "base.Helper", squill.Raw("1"))
	customExtOwned := squill.Owned(extC, "ext.Helper", squill.Raw("1"))
	check(t, "custom base owner on base", squill.New(base).Select(customBaseOwned), `SELECT 1`, nil)
	check(t, "custom derived owner on derived", squill.New(extC).Select(customExtOwned), `SELECT 1`, nil)
	for _, tc := range []struct {
		name   string
		db     *squill.DB
		owned  squill.Expr
		helper string
	}{
		{"custom base owner on derived", squill.New(extC), customBaseOwned, "base.Helper"},
		{"custom derived owner on base", squill.New(base), customExtOwned, "ext.Helper"},
	} {
		sql, args, err := tc.db.Select(tc.owned).ToSQL()
		var de *squill.DialectMismatchError
		if !errors.As(err, &de) || de.Helper != tc.helper {
			t.Errorf("%s: error = %v, want DialectMismatchError for %s", tc.name, err, tc.helper)
			continue
		}
		if sql != "" || args != nil {
			t.Errorf("%s: failed render produced SQL %q args %#v", tc.name, sql, args)
		}
	}
}

func TestFactoryMixingFailsClosed(t *testing.T) {
	ext1 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	ext2 := deriveDialect(t, squill.Postgres, map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	})
	db1, db2 := squill.New(ext1), squill.New(ext2)
	pgDB := pg.Default

	cte := pgDB.With("x", pgDB.Select(ordersUserID).From(orders))
	cases := []struct {
		name string
		q    query
	}{
		{"pg inside derived", db1.Select(usersID).From(users).Where(usersID.InQuery(pgDB.Select(ordersUserID).From(orders)))},
		{"derived inside pg", pgDB.Select(usersID).From(users).Where(usersID.InQuery(db1.Select(ordersUserID).From(orders)))},
		{"derived instance 1 inside instance 2", db2.Select(usersID).From(users).Where(usersID.InQuery(db1.Select(ordersUserID).From(orders)))},
		{"mixed CTE query", db1.Select(usersID).From(cte.Ref()).With(cte)},
		{"mixed union branch", db1.UnionAll(db1.Select(usersID).From(users), pgDB.Select(usersID).From(users))},
		{"mixed create table as", db1.CreateTableAs("t", pgDB.Select(usersID).From(users))},
		{"mixed create view", db1.CreateView("v", pgDB.Select(usersID).From(users))},
		{"mixed insert from select", db1.InsertInto(users).Columns("id").FromSelect(pgDB.Select(usersID).From(users))},
		{"mixed derived table", db1.Select(usersID).From(squill.SubqueryAs(pgDB.Select(usersID).From(users), "d"))},
		{"mixed values subquery", db1.Values([]any{pgDB.Select(usersID).From(users)})},
	}
	for _, tc := range cases {
		sql, args, err := tc.q.ToSQL()
		var de *squill.DialectMismatchError
		if !errors.As(err, &de) || de.Helper != "nested statement" {
			t.Errorf("%s: error = %v, want nested-statement DialectMismatchError", tc.name, err)
			continue
		}
		if sql != "" || args != nil {
			t.Errorf("%s: failed render produced SQL %q args %#v", tc.name, sql, args)
		}
	}

	// A nested builder from a DB with no dialect also fails closed (and names
	// the origin as nil rather than panicking).
	bad := squill.New(nil).Select(ordersUserID).From(orders)
	sql, args, err := db1.Select(usersID).From(users).Where(usersID.InQuery(bad)).ToSQL()
	var de *squill.DialectMismatchError
	if !errors.As(err, &de) || de.Helper != "nested statement" || de.Owner != "nil" || de.Dialect != ext1.Name() {
		t.Errorf("nil-dialect nested error = %v, want DialectMismatchError{nested statement,nil,%s}", err, ext1.Name())
	}
	if sql != "" || args != nil {
		t.Errorf("nil-dialect nested render produced SQL %q args %#v", sql, args)
	}

	// ToRawSQL also fails closed on a mixed query.
	rawMixed := db1.Select(usersID).From(users).Where(usersID.InQuery(pgDB.Select(ordersUserID).From(orders)))
	if got, err := rawMixed.ToRawSQL(); err == nil || got != "" {
		t.Errorf("mixed ToRawSQL = %q, %v; want empty SQL and error", got, err)
	} else if !errors.As(err, &de) || de.Helper != "nested statement" {
		t.Errorf("mixed ToRawSQL error = %v, want nested-statement DialectMismatchError", err)
	}

	// Same dialect identity across DB values is allowed, including user cells.
	sameDerived := db1.Select(usersID).From(users).
		Where(usersID.InQuery(squill.New(ext1).Select(ordersUserID).From(orders)))
	check(t, "same derived dialect across DBs", sameDerived,
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT "orders"."user_id" FROM "orders")`, nil)
	sameBuiltin := pgDB.Select(usersID).From(users).
		Where(usersID.InQuery(squill.New(squill.Postgres).Select(ordersUserID).From(orders)))
	check(t, "same built-in dialect across DBs", sameBuiltin,
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT "orders"."user_id" FROM "orders")`, nil)
	score := squill.NewUnqualifiedField[int64]("score")
	tbl := squill.T("scores")
	sameExtUserCell := db1.Select(score).From(tbl).
		Where(score.InQuery(squill.New(ext1).Select(squill.SemanticFunc[int64]("greatest", score, int64(1))).From(tbl)))
	check(t, "same extended dialect uses user cell", sameExtUserCell,
		`SELECT "score" FROM "scores" WHERE "score" IN (SELECT GREATEST("score", $1) FROM "scores")`, []any{int64(1)})
}
