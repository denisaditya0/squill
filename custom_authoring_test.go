package squill_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
)

func paginationTies(stmt string, limit, offset *uint64) (string, error) {
	if limit == nil {
		return "", fmt.Errorf("squill: WITH TIES requires a limit")
	}
	var b strings.Builder
	b.WriteString(stmt)
	if offset != nil {
		fmt.Fprintf(&b, " OFFSET %d ROWS", *offset)
	}
	fmt.Fprintf(&b, " FETCH FIRST %d ROWS WITH TIES", *limit)
	return b.String(), nil
}

func TestCustomDialectPaginationTies(t *testing.T) {
	d := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureFetchWithTies: squill.SupportNative,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.PaginationTies(paginationTies)
	})
	check(t, "custom with ties",
		squill.New(d).Select(usersID).From(users).
			OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		`SELECT [users].[id] FROM [users] ORDER BY [users].[id] ASC FETCH FIRST 2 ROWS WITH TIES`, nil)

	if _, err := customBuilder(map[squill.Feature]squill.SupportLevel{
		squill.FeatureFetchWithTies: squill.SupportNative,
	}).PaginationTies(nil).Build(); err == nil || !strings.Contains(err.Error(), "PaginationTies function is nil") {
		t.Errorf("nil PaginationTies = %v, want nil-function error", err)
	}
	if _, err := customBuilder(map[squill.Feature]squill.SupportLevel{
		squill.FeatureFetchWithTies: squill.SupportNative,
	}).Build(); err == nil || !strings.Contains(err.Error(), "PaginationTies() is not set") {
		t.Errorf("native ties without paginator = %v, want Build error", err)
	}
}

func TestCustomDialectRegexStyles(t *testing.T) {
	tilde := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureRegexMatch: squill.SupportNative,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.RegexTilde()
	})
	check(t, "custom regex tilde",
		squill.New(tilde).Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		`SELECT [users].[id] FROM [users] WHERE ([users].[name] ~ @p1)`, []any{"^a"})

	fn := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureRegexMatch: squill.SupportNative,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.RegexFunc()
	})
	check(t, "custom regex func",
		squill.New(fn).Select(usersID).From(users).Where(squill.RegexNotMatch(usersName, "^a")),
		`SELECT [users].[id] FROM [users] WHERE NOT REGEXP_LIKE([users].[name], @p1)`, []any{"^a"})

	if _, err := customBuilder(map[squill.Feature]squill.SupportLevel{
		squill.FeatureRegexMatch: squill.SupportNative,
	}).Build(); err == nil || !strings.Contains(err.Error(), "RegexTilde() or RegexFunc() is not set") {
		t.Errorf("native regex without style = %v, want Build error", err)
	}
}

func TestCustomDialectNullSafeEq(t *testing.T) {
	d := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureIsDistinctFrom: squill.SupportEmulated,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.NullSafeEq()
	})
	db := squill.New(d)
	check(t, "custom null-safe distinct",
		db.Select(usersID).From(users).Where(usersName.IsDistinctFrom("x")),
		`SELECT [users].[id] FROM [users] WHERE NOT ([users].[name] <=> @p1)`, []any{"x"})
	check(t, "custom null-safe not distinct",
		db.Select(usersID).From(users).Where(usersName.IsNotDistinctFrom("x")),
		`SELECT [users].[id] FROM [users] WHERE [users].[name] <=> @p1`, []any{"x"})

	// SupportNone is authoritative: no null-safe rendering, even with the hook.
	none := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureIsDistinctFrom: squill.SupportNone,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.NullSafeEq()
	})
	checkErr(t, "custom null-safe unsupported",
		squill.New(none).Select(usersID).From(users).Where(usersName.IsDistinctFrom("x")),
		squill.FeatureIsDistinctFrom)
	checkErr(t, "custom is true unsupported",
		squill.New(none).Select(usersID).From(users).Where(squill.IsTrue(usersActive)),
		squill.FeatureIsTrue)
	checkErr(t, "custom is unknown unsupported",
		squill.New(none).Select(usersID).From(users).Where(squill.IsUnknown(usersActive)),
		squill.FeatureIsUnknown)
}

func TestCustomDialectDropIndexOnTable(t *testing.T) {
	d := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.DropIndexOnTable()
	})
	check(t, "custom drop index on table",
		squill.New(d).DropIndex("idx").On("users"),
		`DROP INDEX [idx] ON [users]`, nil)
}

func TestCustomDialectLiteralBackslashUnsafe(t *testing.T) {
	d := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.LiteralBackslashUnsafe()
	})
	expectErrContains(t, "custom backslash unsafe",
		squill.New(d).CreateTable("t").Column("body", squill.Text).Default(`a\b`),
		"backslash")

	// The default posture still allows the literal; the hook only narrows it.
	plain := buildCustom(t, nil, nil)
	check(t, "custom backslash allowed by default",
		squill.New(plain).CreateTable("t").Column("body", squill.Text).Default(`a\b`),
		`CREATE TABLE [t] ([body] NVARCHAR(MAX) DEFAULT 'a\b')`, nil)
}

func TestCustomDialectParamBudgets(t *testing.T) {
	d := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.ParamBudgets(0, 2)
	})
	db := squill.New(d)

	over := db.Select(usersID).From(users).Where(usersID.In(int64(1), int64(2), int64(3)))
	expectErrContains(t, "custom IN budget", over, "at most 2")
	expectErrContains(t, "custom IN budget remedy", over, "InChunked")

	check(t, "custom chunked IN budget",
		db.Select(usersID).From(users).Where(usersID.InChunked(int64(1), int64(2), int64(3))),
		`SELECT [users].[id] FROM [users] WHERE ([users].[id] IN (@p1, @p2) OR [users].[id] IN (@p3))`,
		[]any{int64(1), int64(2), int64(3)})

	budgetDB := squill.New(buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.ParamBudgets(1, 0)
	}))
	twoBinds := budgetDB.Select(usersID).From(users).
		Where(usersID.Eq(int64(1)), usersName.Eq("a"))
	expectErrContains(t, "custom statement budget", twoBinds, "more than 1 bound parameters")

	if _, err := customBuilder(nil).ParamBudgets(-1, 0).Build(); err == nil || !strings.Contains(err.Error(), "must be >= 0") {
		t.Errorf("negative budget = %v, want validation error", err)
	}
}

func TestDeriveDialectNameOverride(t *testing.T) {
	d, err := squill.DeriveDialect(squill.MySQL).Name("mariadb").Build()
	if err != nil {
		t.Fatalf("derive mariadb: %v", err)
	}
	if got := d.Name(); got != "mariadb" {
		t.Errorf("derived Name() = %q, want mariadb", got)
	}
	if got := squill.MySQL.Name(); got != "mysql" {
		t.Errorf("base Name() = %q, want mysql (unchanged)", got)
	}

	// The rename is display-only: unsupported-feature errors name mariadb,
	// while the inherited MySQL family and hooks keep working.
	_, _, err = squill.New(d).Select(usersID).From(users).ForNoKeyUpdate().ToSQL()
	var ue *squill.UnsupportedError
	if !okUnsupported(err, &ue) || ue.Dialect != "mariadb" || ue.Feature != squill.FeatureForNoKeyUpdate {
		t.Errorf("renamed derived error = %v, want UnsupportedError naming mariadb", err)
	}

	if _, err := squill.NewDialect("x").Name("").Build(); err == nil || !strings.Contains(err.Error(), "non-empty name") {
		t.Errorf("empty custom name = %v, want non-empty name error", err)
	}
	if _, err := squill.DeriveDialect(squill.MySQL).Name("  ").Build(); err == nil || !strings.Contains(err.Error(), "non-empty name") {
		t.Errorf("blank derived name = %v, want non-empty name error", err)
	}
}

func okUnsupported(err error, target **squill.UnsupportedError) bool {
	ue, ok := err.(*squill.UnsupportedError)
	if ok {
		*target = ue
	}
	return ok
}

func TestCustomDialectAuthoringHardening(t *testing.T) {
	// A blank-name builder keeps a valid internal dialect, so chained setters
	// cannot panic; Build still fails closed.
	blank := squill.NewDialect("")
	if _, err := blank.Name("later").Quote(bracketQuote).Build(); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("blank name chain = %v, want name error", err)
	}

	// Build returns an independent dialect: later builder mutation does not
	// change the already-built value.
	b := customBuilder(nil)
	d, err := b.Build()
	if err != nil {
		t.Fatalf("build custom: %v", err)
	}
	b.Name("later")
	if got := d.Name(); got != "custom" {
		t.Errorf("built dialect Name() = %q after builder mutation, want custom", got)
	}

	// Invalid support levels are rejected like invalid function levels.
	over := customFeatures(nil)
	over[squill.FeatureForUpdate] = squill.SupportLevel(42)
	if _, err := customBuilder(nil).Features(over).Build(); err == nil || !strings.Contains(err.Error(), "invalid support level") {
		t.Errorf("invalid feature level = %v, want validation error", err)
	}

	// Ties with OFFSET and unsupported cells fail/render as declared.
	ties := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureFetchWithTies: squill.SupportNative,
	}, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.PaginationTies(paginationTies)
	})
	check(t, "custom with ties offset",
		squill.New(ties).Select(usersID).From(users).
			OrderBy(squill.Asc(usersID)).Limit(2).Offset(1).WithTies(),
		`SELECT [users].[id] FROM [users] ORDER BY [users].[id] ASC OFFSET 1 ROWS FETCH FIRST 2 ROWS WITH TIES`, nil)
	noneTies := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureFetchWithTies: squill.SupportNone,
	}, nil)
	checkErr(t, "custom ties unsupported",
		squill.New(noneTies).Select(usersID).From(users).
			OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		squill.FeatureFetchWithTies)
	noneRegex := buildCustom(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureRegexMatch: squill.SupportNone,
	}, nil)
	checkErr(t, "custom regex unsupported",
		squill.New(noneRegex).Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		squill.FeatureRegexMatch)
	noneAll := buildCustom(t, nil, nil)
	checkErr(t, "custom ilike unsupported",
		squill.New(noneAll).Select(usersID).From(users).Where(usersName.ILike("%a%")),
		squill.FeatureILike)
	checkErr(t, "custom nulls ordering unsupported",
		squill.New(noneAll).Select(usersID).From(users).OrderBy(squill.Asc(usersID).NullsLast()),
		squill.FeatureNullsOrdering)

	// DropIndexOnTable still requires the table.
	onTable := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.DropIndexOnTable()
	})
	expectErrContains(t, "custom drop index missing table",
		squill.New(onTable).DropIndex("idx"), "requires On(table)")

	// LiteralBackslashUnsafe covers the StringAgg separator sink too.
	unsafe := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.LiteralBackslashUnsafe().StringAgg(squill.StringAggMySQL)
	})
	expectErrContains(t, "custom string agg backslash",
		squill.New(unsafe).Select(squill.StringAgg(usersName, `a\b`)).From(users),
		"backslash")

	// A custom statement budget drives InsertBuilder.Chunked.
	budget := buildCustom(t, nil, func(b *squill.DialectBuilder) *squill.DialectBuilder {
		return b.ParamBudgets(3, 0)
	})
	chunks, err := squill.New(budget).InsertInto(users).Columns("id", "name").
		Values(int64(1), "a").Values(int64(2), "b").Chunked(0)
	if err != nil {
		t.Fatalf("custom Chunked: %v", err)
	}
	if len(chunks) != 2 {
		t.Errorf("chunks = %d, want 2", len(chunks))
	}

	// A renamed derived dialect keeps the base built-in family.
	maria, err := squill.DeriveDialect(squill.MySQL).Name("mariadb").Build()
	if err != nil {
		t.Fatalf("derive mariadb: %v", err)
	}
	check(t, "renamed derived keeps mysql family",
		squill.New(maria).Select(mysql.Now()).From(users),
		"SELECT NOW() FROM `users`", nil)
}
