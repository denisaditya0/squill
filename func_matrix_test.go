package squill_test

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
)

// wrappedDialect is an external Dialect implementation (not *dialect, not
// NewDialect): it exercises the safe fallback path.
type wrappedDialect struct{ squill.Dialect }

func TestFunctionSupportEdgeCases(t *testing.T) {
	if c := squill.FunctionSupport(nil, squill.FunctionLower); c.Level != squill.SupportNone || !strings.Contains(c.Reason, "no dialect") {
		t.Errorf("nil dialect = %+v, want unsupported/no dialect", c)
	}
	if c := squill.FunctionSupport(squill.Postgres, squill.Function("nope")); c.Level != squill.SupportNone || !strings.Contains(c.Reason, "unknown function") {
		t.Errorf("unknown function = %+v, want unsupported/unknown", c)
	}
	c := squill.FunctionSupport(squill.Postgres, squill.FunctionLower)
	if c.Level != squill.SupportNative || c.Name != "LOWER" || c.Reason != "" || c.Alternate != "" {
		t.Errorf("postgres lower = %+v", c)
	}
}

func TestFunctionMatrixShapeAndMarkdown(t *testing.T) {
	builtins := squill.BuiltinDialects()
	rows := squill.FunctionMatrix()
	if len(rows) != len(builtins) {
		t.Fatalf("matrix rows = %d, want %d", len(rows), len(builtins))
	}
	md := squill.FunctionMatrixMarkdown()
	for _, d := range builtins {
		if !strings.Contains(md, "| "+d.Name()+" |") {
			t.Errorf("markdown header missing dialect %q", d.Name())
		}
	}
	for i, row := range rows {
		if row.Dialect != builtins[i].Name() {
			t.Errorf("row %d dialect = %q, want %q", i, row.Dialect, builtins[i].Name())
		}
		for _, fn := range squill.AllFunctions {
			cell, ok := row.Functions[fn]
			if !ok {
				t.Errorf("row %q missing function %q", row.Dialect, fn)
				continue
			}
			if want := squill.FunctionSupport(builtins[i], fn); cell != want {
				t.Errorf("row %q function %q = %+v, FunctionSupport = %+v", row.Dialect, fn, cell, want)
			}
			if !strings.Contains(md, "| "+string(fn)+" |") {
				t.Errorf("markdown matrix missing function row %q", fn)
			}
		}
	}
}

func TestFunctionMatrixBehavior(t *testing.T) {
	builders := []struct {
		fn    squill.Function
		build func(*squill.DB) query
	}{
		{squill.FunctionCoalesce, func(db *squill.DB) query {
			return db.Select(squill.Coalesce(usersName, "fallback")).From(users)
		}},
		{squill.FunctionNullIf, func(db *squill.DB) query {
			return db.Select(squill.NullIf(usersName, "n/a")).From(users)
		}},
		{squill.FunctionLower, func(db *squill.DB) query {
			return db.Select(squill.Lower(usersName)).From(users)
		}},
		{squill.FunctionUpper, func(db *squill.DB) query {
			return db.Select(squill.Upper(usersName)).From(users)
		}},
		{squill.FunctionLength, func(db *squill.DB) query {
			return db.Select(squill.Length(usersName)).From(users)
		}},
		{squill.FunctionSubstr, func(db *squill.DB) query {
			return db.Select(squill.Substr(usersName, 1, 3)).From(users)
		}},
		{squill.FunctionRound, func(db *squill.DB) query {
			return db.Select(squill.Round(ordersTotal, 2)).From(orders)
		}},
		{squill.FunctionAbs, func(db *squill.DB) query {
			return db.Select(squill.Abs(ordersTotal)).From(orders)
		}},
		{squill.FunctionLeast, func(db *squill.DB) query {
			return db.Select(squill.Least(usersID, squill.Val(int64(0)), squill.Null[int64]())).From(users)
		}},
		{squill.FunctionDateTrunc, func(db *squill.DB) query {
			return db.Select(squill.DateTrunc(squill.DateDay, squill.RawValue[time.Time]("CURRENT_TIMESTAMP"))).From(users)
		}},
		{squill.FunctionCount, func(db *squill.DB) query {
			return db.Select(squill.Count(usersID)).From(users)
		}},
		{squill.FunctionSum, func(db *squill.DB) query {
			return db.Select(squill.Sum(ordersTotal)).From(orders)
		}},
		{squill.FunctionAvg, func(db *squill.DB) query {
			return db.Select(squill.Avg(ordersTotal)).From(orders)
		}},
		{squill.FunctionMin, func(db *squill.DB) query {
			return db.Select(squill.Min(ordersTotal)).From(orders)
		}},
		{squill.FunctionMax, func(db *squill.DB) query {
			return db.Select(squill.Max(ordersTotal)).From(orders)
		}},
	}
	wantNames := map[squill.Function]string{
		squill.FunctionCoalesce:  "COALESCE",
		squill.FunctionNullIf:    "NULLIF",
		squill.FunctionLower:     "LOWER",
		squill.FunctionUpper:     "UPPER",
		squill.FunctionLength:    "LENGTH",
		squill.FunctionSubstr:    "SUBSTR",
		squill.FunctionRound:     "ROUND",
		squill.FunctionAbs:       "ABS",
		squill.FunctionLeast:     "LEAST",
		squill.FunctionDateTrunc: "date_trunc",
		squill.FunctionCount:     "COUNT",
		squill.FunctionSum:       "SUM",
		squill.FunctionAvg:       "AVG",
		squill.FunctionMin:       "MIN",
		squill.FunctionMax:       "MAX",
	}
	known := make(map[squill.Function]bool, len(squill.AllFunctions))
	for _, fn := range squill.AllFunctions {
		known[fn] = true
	}
	for _, tc := range builders {
		if !known[tc.fn] {
			t.Fatalf("behavior case %q is not in AllFunctions", tc.fn)
		}
	}
	for _, f := range factories() {
		for _, tc := range builders {
			cell := squill.FunctionSupport(f.db.Dialect(), tc.fn)
			sql, args, err := tc.build(f.db).ToSQL()
			switch cell.Level {
			case squill.SupportNative:
				if err != nil {
					t.Errorf("%s/%s unexpected error: %v", f.name, tc.fn, err)
					continue
				}
				if cell.Name != wantNames[tc.fn] {
					t.Errorf("%s/%s cell Name = %q, want %q", f.name, tc.fn, cell.Name, wantNames[tc.fn])
				}
				if !strings.Contains(sql, cell.Name+"(") {
					t.Errorf("%s/%s SQL = %q, want %s(...)", f.name, tc.fn, sql, cell.Name)
				}
			case squill.SupportNone:
				if err == nil {
					t.Errorf("%s/%s expected unsupported error, got SQL %q args %#v", f.name, tc.fn, sql, args)
					continue
				}
				var ue *squill.UnsupportedFunctionError
				if !errors.As(err, &ue) {
					t.Errorf("%s/%s expected *UnsupportedFunctionError, got %T: %v", f.name, tc.fn, err, err)
					continue
				}
				if ue.Function != tc.fn || ue.Dialect != f.db.Dialect().Name() {
					t.Errorf("%s/%s error = %+v", f.name, tc.fn, ue)
				}
				if cell.Reason == "" {
					t.Errorf("%s/%s None cell has no gap Reason", f.name, tc.fn)
				}
				if sql != "" || args != nil {
					t.Errorf("%s/%s failed render produced SQL %q args %#v", f.name, tc.fn, sql, args)
				}
			default:
				t.Errorf("%s/%s unexpected level %v", f.name, tc.fn, cell.Level)
			}
		}
	}
}

func TestFunctionMatrixCustomFallback(t *testing.T) {
	d := customDialect(t, nil)
	db := squill.New(d)

	check(t, "custom fallback portable",
		db.Select(squill.Coalesce(usersName, "x"), squill.Lower(usersName)).From(users),
		`SELECT COALESCE([users].[name], @p1), LOWER([users].[name]) FROM [users]`,
		[]any{"x"})

	c := squill.FunctionSupport(d, squill.FunctionLower)
	if c.Level != squill.SupportNative || c.Name != "LOWER" {
		t.Errorf("custom fallback FunctionSupport = %+v, want native LOWER", c)
	}

	// A hand-written external Dialect (not *dialect) gets the same fallback.
	ext := wrappedDialect{Dialect: squill.Postgres}
	check(t, "external fallback",
		squill.New(ext).Select(squill.Length(usersName)).From(users),
		`SELECT LENGTH("users"."name") FROM "users"`, nil)
	c = squill.FunctionSupport(ext, squill.FunctionLength)
	if c.Level != squill.SupportNative || c.Name != "LENGTH" {
		t.Errorf("external fallback FunctionSupport = %+v, want native LENGTH", c)
	}

	// Semantic functions are not portable standard names: unknown dialects fail
	// closed until a cell is declared.
	for _, fn := range []squill.Function{squill.FunctionLeast, squill.FunctionDateTrunc} {
		if c := squill.FunctionSupport(d, fn); c.Level != squill.SupportNone || c.Reason == "" {
			t.Errorf("custom fallback %s = %+v, want unsupported with reason", fn, c)
		}
		if c := squill.FunctionSupport(ext, fn); c.Level != squill.SupportNone || c.Reason == "" {
			t.Errorf("external fallback %s = %+v, want unsupported with reason", fn, c)
		}
	}
	_, _, err := db.Select(squill.Least(usersID, squill.Val(int64(0)))).From(users).ToSQL()
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) || ue.Function != squill.FunctionLeast {
		t.Errorf("custom Least error = %v, want *UnsupportedFunctionError for least", err)
	}
}

func TestFunctionMatrixCustomFunctions(t *testing.T) {
	cells := map[squill.Function]squill.FunctionCell{
		squill.FunctionLower: {
			Level:     squill.SupportNone,
			Reason:    "custom has no LOWER",
			Alternate: "use a dialect helper",
		},
		squill.FunctionUpper: {Level: squill.SupportNative, Name: "UPPERB"},
		squill.FunctionLeast: {Level: squill.SupportNative, Name: "LEAST"},
	}
	d, err := squill.NewDialect("mssqllike").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(simplePagination).
		Features(customFeatures(nil)).
		Functions(cells).
		Build()
	if err != nil {
		t.Fatalf("build custom dialect: %v", err)
	}
	// Build copied the map; mutating the caller's map must not affect rendering.
	cells[squill.FunctionUpper] = squill.FunctionCell{Level: squill.SupportNative, Name: "HACKED"}
	db := squill.New(d)

	check(t, "custom native spelling",
		db.Select(squill.Upper(usersName)).From(users),
		`SELECT UPPERB([users].[name]) FROM [users]`, nil)
	check(t, "custom native least",
		db.Select(squill.Least(usersID, squill.Val(int64(0)))).From(users),
		`SELECT LEAST([users].[id], @p1) FROM [users]`, []any{int64(0)})
	check(t, "omitted function keeps fallback",
		db.Select(squill.Coalesce(usersName, "x")).From(users),
		`SELECT COALESCE([users].[name], @p1) FROM [users]`, []any{"x"})

	sql, args, err := db.Select(squill.Lower(usersName)).From(users).ToSQL()
	if err == nil {
		t.Fatalf("expected unsupported function error, got SQL %q args %#v", sql, args)
	}
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) {
		t.Fatalf("expected *UnsupportedFunctionError, got %T: %v", err, err)
	}
	if ue.Function != squill.FunctionLower || ue.Dialect != "mssqllike" ||
		ue.Reason != "custom has no LOWER" || ue.Alternate != "use a dialect helper" {
		t.Errorf("error = %+v", ue)
	}
	if !strings.Contains(err.Error(), "custom has no LOWER") || !strings.Contains(err.Error(), "alternate: use a dialect helper") {
		t.Errorf("error text = %q", err.Error())
	}
	if sql != "" || args != nil {
		t.Errorf("failed render produced SQL %q args %#v, want empty/nil", sql, args)
	}

	c := squill.FunctionSupport(d, squill.FunctionLower)
	if c.Level != squill.SupportNone || c.Reason != "custom has no LOWER" || c.Alternate != "use a dialect helper" {
		t.Errorf("custom none FunctionSupport = %+v", c)
	}
	c = squill.FunctionSupport(d, squill.FunctionUpper)
	if c.Level != squill.SupportNative || c.Name != "UPPERB" {
		t.Errorf("custom native FunctionSupport = %+v", c)
	}
}

func TestFunctionMatrixCustomConfigValidation(t *testing.T) {
	build := func(cells map[squill.Function]squill.FunctionCell) error {
		_, err := squill.NewDialect("x").
			Quote(bracketQuote).
			Placeholder(atP).
			Pagination(simplePagination).
			Features(customFeatures(nil)).
			Functions(cells).
			Build()
		return err
	}
	cases := []struct {
		name  string
		cells map[squill.Function]squill.FunctionCell
		want  string
	}{
		{"nil map", nil, "Functions map is nil"},
		{"invalid function id", map[squill.Function]squill.FunctionCell{
			squill.Function("bad id"): {Level: squill.SupportNative, Name: "BAD"},
		}, "invalid function id"},
		{"native empty name", map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportNative},
		}, "requires a valid SQL name"},
		{"native invalid name", map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportNative, Name: "lower; DROP TABLE x"},
		}, "requires a valid SQL name"},
		{"none invalid name", map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportNone, Name: "bad name"},
		}, "invalid SQL name"},
		{"emulated rejected", map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportEmulated},
		}, "SupportEmulated"},
		{"date_trunc native rejected", map[squill.Function]squill.FunctionCell{
			squill.FunctionDateTrunc: {Level: squill.SupportNative, Name: "date_trunc"},
		}, "requires dialect grammar"},
		{"dialect-only native rejected", map[squill.Function]squill.FunctionCell{
			squill.FunctionToChar: {Level: squill.SupportNative, Name: "to_char"},
		}, "dialect-only"},
		{"invalid level", map[squill.Function]squill.FunctionCell{
			squill.FunctionLower: {Level: squill.SupportLevel(42)},
		}, "invalid support level"},
	}
	for _, tc := range cases {
		err := build(tc.cells)
		if err == nil {
			t.Errorf("%s: expected error containing %q, got nil", tc.name, tc.want)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %q, want substring %q", tc.name, err, tc.want)
		}
	}
}

// TestFunctionMatrixDocsInSync keeps the reference matrix in sync with the
// function matrix. Update with:
// SQUILL_UPDATE_DOCS=1 go test -run TestFunctionMatrixDocsInSync .
func TestFunctionMatrixDocsInSync(t *testing.T) {
	const start = "<!-- function-matrix:start -->"
	const end = "<!-- function-matrix:end -->"
	const path = "docs/reference.md"

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	i := strings.Index(content, start)
	j := strings.Index(content, end)
	if i < 0 || j < 0 || j < i {
		t.Fatalf("%s is missing the %s / %s markers", path, start, end)
	}
	got := strings.TrimSpace(content[i+len(start) : j])
	want := strings.TrimSpace(squill.FunctionMatrixMarkdown())
	if got == want {
		return
	}
	if os.Getenv("SQUILL_UPDATE_DOCS") == "1" {
		updated := content[:i+len(start)] + "\n" + want + "\n" + content[j:]
		if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("docs/reference.md function matrix is out of date.\n"+
		"Update with: SQUILL_UPDATE_DOCS=1 go test -run TestFunctionMatrixDocsInSync .\n"+
		"--- got ---\n%s\n--- want ---\n%s", got, want)
}

func TestFunctionMatrixDialectOnlyRows(t *testing.T) {
	cases := []struct {
		fn         squill.Function
		pgName     string
		oracleName string
	}{
		{squill.FunctionToChar, "to_char", "TO_CHAR"},
		{squill.FunctionJSONBArrayElementsText, "jsonb_array_elements_text", ""},
		{squill.FunctionConcat, "concat", ""},
		{squill.FunctionGenRandomUUID, "gen_random_uuid", ""},
	}
	for _, tc := range cases {
		if cell := squill.FunctionSupport(squill.Postgres, tc.fn); cell.Level != squill.SupportNative || cell.Name != tc.pgName {
			t.Errorf("postgres %s = %+v, want native %q", tc.fn, cell, tc.pgName)
		}
		for _, d := range []squill.Dialect{squill.Oracle12, squill.Oracle11} {
			cell := squill.FunctionSupport(d, tc.fn)
			if tc.oracleName != "" {
				if cell.Level != squill.SupportNative || cell.Name != tc.oracleName {
					t.Errorf("%s %s = %+v, want native %q", d.Name(), tc.fn, cell, tc.oracleName)
				}
				continue
			}
			if cell.Level != squill.SupportNone || cell.Reason == "" || cell.Alternate == "" {
				t.Errorf("%s %s = %+v, want unsupported gap entry", d.Name(), tc.fn, cell)
			}
		}
		for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite} {
			cell := squill.FunctionSupport(d, tc.fn)
			if cell.Level != squill.SupportNone || cell.Reason == "" || cell.Alternate == "" {
				t.Errorf("%s %s = %+v, want unsupported gap entry", d.Name(), tc.fn, cell)
			}
		}
	}
	// Dialect-only rows are not core callable helpers, so custom dialects get
	// the fail-closed fallback.
	d := customDialect(t, nil)
	for _, fn := range []squill.Function{
		squill.FunctionToChar, squill.FunctionJSONBArrayElementsText,
		squill.FunctionConcat, squill.FunctionGenRandomUUID,
	} {
		if cell := squill.FunctionSupport(d, fn); cell.Level != squill.SupportNone || cell.Reason == "" {
			t.Errorf("custom fallback %s = %+v, want unsupported with reason", fn, cell)
		}
	}
}
