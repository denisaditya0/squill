package squill_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

func bracketQuote(s string) string {
	return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
}

func atP(n int) string { return fmt.Sprintf("@p%d", n) }

func simplePagination(stmt string, limit, offset *uint64) (string, error) {
	switch {
	case limit != nil && offset != nil:
		return fmt.Sprintf("%s LIMIT %d OFFSET %d", stmt, *limit, *offset), nil
	case limit != nil:
		return fmt.Sprintf("%s LIMIT %d", stmt, *limit), nil
	case offset != nil:
		return fmt.Sprintf("%s OFFSET %d", stmt, *offset), nil
	}
	return stmt, nil
}

func customFeatures(overrides map[squill.Feature]squill.SupportLevel) map[squill.Feature]squill.SupportLevel {
	m := make(map[squill.Feature]squill.SupportLevel, len(squill.AllFeatures))
	for _, f := range squill.AllFeatures {
		m[f] = squill.SupportNone
	}
	for f, lvl := range overrides {
		m[f] = lvl
	}
	return m
}

func customDialect(t *testing.T, over map[squill.Feature]squill.SupportLevel) squill.Dialect {
	t.Helper()
	d, err := squill.NewDialect("mssqllike").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(simplePagination).
		Features(customFeatures(over)).
		Types(map[squill.Type]string{
			squill.Int32:       "INT",
			squill.BigInt:      "BIGINT",
			squill.Text:        "NVARCHAR(MAX)",
			squill.Bool:        "BIT",
			squill.VarChar(20): "NVARCHAR(%d)",
		}).
		Build()
	if err != nil {
		t.Fatalf("build custom dialect: %v", err)
	}
	return d
}

func TestCustomDialectRendering(t *testing.T) {
	d := customDialect(t, nil)
	db := squill.New(d)

	check(t, "custom select", db.Select(usersID, usersName).From(users).
		Where(usersID.Eq(int64(7))).
		OrderBy(squill.Asc(usersID)).
		Limit(5),
		`SELECT [users].[id], [users].[name] FROM [users] WHERE [users].[id] = @p1 ORDER BY [users].[id] ASC LIMIT 5`,
		[]any{int64(7)})

	check(t, "custom ddl", db.CreateTable("t").
		Column("id", squill.Int32).PrimaryKey().
		Column("name", squill.Text).
		Column("active", squill.Bool),
		`CREATE TABLE [t] ([id] INT PRIMARY KEY, [name] NVARCHAR(MAX), [active] BIT)`, nil)

	// Unmapped type and unsupported feature cells fail closed.
	_, _, err := db.CreateTable("t").Column("payload", squill.Bytes).ToSQL()
	if err == nil || !strings.Contains(err.Error(), "column type") {
		t.Errorf("unmapped custom type = %v, want column type unsupported", err)
	}
	checkErr(t, "custom unsupported lock", db.Select(usersID).From(users).ForUpdate(), squill.FeatureForUpdate)

	if d.Support(squill.FeatureForUpdate) != squill.SupportNone || d.Supports(squill.FeatureForUpdate) {
		t.Errorf("custom dialect should report unsupported FOR UPDATE")
	}

	// Offset without Limit is gated by FeatureOffsetOnly, not by the
	// Pagination hook: a SupportNone cell fails closed even though
	// simplePagination would render a bare OFFSET.
	checkErr(t, "custom offset-only unsupported",
		db.Select(usersID).From(users).Offset(5), squill.FeatureOffsetOnly)
	check(t, "custom offset with limit",
		db.Select(usersID).From(users).Limit(5).Offset(3),
		`SELECT [users].[id] FROM [users] LIMIT 5 OFFSET 3`, nil)

	// A dialect declaring SupportNative renders offset-only via its hook.
	off := customDialect(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureOffsetOnly: squill.SupportNative,
	})
	check(t, "custom offset-only native",
		squill.New(off).Select(usersID).From(users).Offset(5),
		`SELECT [users].[id] FROM [users] OFFSET 5`, nil)
}

func TestCustomDialectOptionalCapabilities(t *testing.T) {
	d, err := squill.NewDialect("mssqllike").
		Quote(bracketQuote).
		Placeholder(atP).
		Pagination(simplePagination).
		Features(customFeatures(map[squill.Feature]squill.SupportLevel{
			squill.FeatureJSONAgg:             squill.SupportNative,
			squill.FeatureBitwiseXor:          squill.SupportNative,
			squill.FeatureLockOf:              squill.SupportNative,
			squill.FeatureForUpdate:           squill.SupportNative,
			squill.FeatureWindow:              squill.SupportNative,
			squill.FeatureWindowRangeInterval: squill.SupportNative,
		})).
		Types(map[squill.Type]string{
			squill.Int32: "INT",
			squill.Text:  "NVARCHAR(MAX)",
			squill.Bool:  "BIT",
		}).
		JSONAgg("JSON_ARRAYAGG").
		BitXorOperator("^").
		LockOfTables().
		IntervalStandard().
		Build()
	if err != nil {
		t.Fatalf("build custom dialect: %v", err)
	}
	db := squill.New(d)

	check(t, "custom json agg", db.Select(squill.JSONAgg(usersName)).From(users),
		`SELECT JSON_ARRAYAGG([users].[name]) FROM [users]`, nil)

	check(t, "custom bitxor", db.Select(squill.BitXor(usersID, usersID)).From(users),
		`SELECT ([users].[id] ^ [users].[id]) FROM [users]`, nil)

	check(t, "custom lock of tables", db.Select(usersID).From(users).ForUpdate().ForUpdateOf(users),
		`SELECT [users].[id] FROM [users] FOR UPDATE OF [users]`, nil)

	check(t, "custom interval frame", db.Select(squill.Sum(ordersTotal).Over(
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
	)).From(orders),
		`SELECT SUM([orders].[total]) OVER (ORDER BY [orders].[id] ASC RANGE BETWEEN INTERVAL '1' DAY PRECEDING AND CURRENT ROW) FROM [orders]`, nil)
}

func TestCustomDialectBuilderValidation(t *testing.T) {
	if _, err := squill.NewDialect("").Build(); err == nil || !strings.Contains(err.Error(), "name") {
		t.Errorf("empty name = %v, want name error", err)
	}
	if _, err := squill.NewDialect("x").Build(); err == nil || !strings.Contains(err.Error(), "Quote") {
		t.Errorf("missing quote = %v, want Quote error", err)
	}
	if _, err := squill.NewDialect("x").Quote(bracketQuote).Build(); err == nil || !strings.Contains(err.Error(), "Placeholder") {
		t.Errorf("missing placeholder = %v, want Placeholder error", err)
	}
	base := squill.NewDialect("x").Quote(bracketQuote).Placeholder(atP)
	if _, err := base.Build(); err == nil || !strings.Contains(err.Error(), "Pagination") {
		t.Errorf("missing pagination = %v, want Pagination error", err)
	}
	base = base.Pagination(simplePagination)
	if _, err := base.Build(); err == nil || !strings.Contains(err.Error(), "Features") {
		t.Errorf("missing features = %v, want Features error", err)
	}

	// Incomplete feature map is rejected with the missing cells listed.
	if _, err := squill.NewDialect("x").Quote(bracketQuote).Placeholder(atP).
		Pagination(simplePagination).
		Features(map[squill.Feature]squill.SupportLevel{squill.FeatureILike: squill.SupportNative}).
		Build(); err == nil || !strings.Contains(err.Error(), "missing feature cells") {
		t.Errorf("incomplete features = %v, want completeness error", err)
	}

	// Unknown feature cells are rejected too.
	over := customFeatures(nil)
	over[squill.Feature("BOGUS")] = squill.SupportNative
	if _, err := squill.NewDialect("x").Quote(bracketQuote).Placeholder(atP).
		Pagination(simplePagination).Features(over).Build(); err == nil || !strings.Contains(err.Error(), "unknown feature") {
		t.Errorf("unknown feature = %v, want unknown-feature error", err)
	}

	// Built dialect copies the caller's maps.
	m := customFeatures(nil)
	d, err := squill.NewDialect("copy").Quote(bracketQuote).Placeholder(atP).
		Pagination(simplePagination).Features(m).Build()
	if err != nil {
		t.Fatal(err)
	}
	m[squill.FeatureForUpdate] = squill.SupportNative
	if d.Support(squill.FeatureForUpdate) != squill.SupportNone {
		t.Errorf("built dialect shares the caller feature map")
	}
}
