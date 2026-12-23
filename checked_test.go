package squill_test

import (
	"math"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func expectCheckedErr(t *testing.T, name string, q interface{ ToSQL() (string, []any, error) }, wants ...string) {
	t.Helper()
	sql, args, err := q.ToSQL()
	if err == nil {
		t.Fatalf("%s: expected an error, got sql %q args %#v", name, sql, args)
	}
	if sql != "" || args != nil {
		t.Errorf("%s: error leaked sql %q args %#v", name, sql, args)
	}
	for _, w := range wants {
		if !strings.Contains(err.Error(), w) {
			t.Errorf("%s: error = %q, want substring %q", name, err, w)
		}
	}
}

func intWhere(typ squill.SQLType, v any) interface{ ToSQL() (string, []any, error) } {
	tbl := squill.T("t")
	f := squill.NewFieldChecked[any](tbl, "c", typ)
	return pg.Default.Select(squill.Raw("1")).From(tbl).Where(f.Eq(v))
}

func TestCheckedIntegerDomains(t *testing.T) {
	tbl := squill.T("t")
	ok := func(name string, typ squill.SQLType, v any) {
		t.Helper()
		f := squill.NewFieldChecked[any](tbl, "c", typ)
		q := pg.Default.Select(squill.Raw("1")).From(tbl).Where(f.Eq(v))
		if sql, args, err := q.ToSQL(); err != nil {
			t.Errorf("%s: %v must be accepted (%T)", name, v, v)
		} else if len(args) != 1 {
			t.Errorf("%s: args = %v", name, args)
		} else {
			_ = sql
		}
	}
	bad := func(name string, typ squill.SQLType, v any, typeName string) {
		t.Helper()
		expectCheckedErr(t, name, intWhere(typ, v), "out of range", typeName)
	}

	ok("int2 max", squill.SQLInt2, int16(math.MaxInt16))
	ok("int2 min", squill.SQLInt2, int16(math.MinInt16))
	ok("int2 wider go", squill.SQLInt2, 32767)
	bad("int2 high", squill.SQLInt2, 32768, "int2")
	bad("int2 low", squill.SQLInt2, -32769, "int2")

	ok("int4 max", squill.SQLInt4, math.MaxInt32)
	ok("int4 min", squill.SQLInt4, math.MinInt32)
	bad("int4 high", squill.SQLInt4, int64(2_147_483_648), "int4")
	bad("int4 low", squill.SQLInt4, int64(-2_147_483_649), "int4")

	ok("int8 max", squill.SQLInt8, int64(math.MaxInt64))
	ok("int8 min", squill.SQLInt8, int64(math.MinInt64))
	ok("int8 unsigned fits", squill.SQLInt8, uint64(math.MaxInt64))
	bad("int8 uint too big", squill.SQLInt8, uint64(math.MaxInt64)+1, "int8")

	ok("uint8 max", squill.SQLUint8, uint8(255))
	ok("uint8 zero", squill.SQLUint8, 0)
	bad("uint8 negative", squill.SQLUint8, -1, "uint8")
	bad("uint8 high", squill.SQLUint8, 256, "uint8")

	ok("uint16 max", squill.SQLUint16, 65535)
	bad("uint16 high", squill.SQLUint16, 65536, "uint16")

	ok("uint24 max", squill.SQLUint24, 16_777_215)
	bad("uint24 high", squill.SQLUint24, 16_777_216, "uint24")

	ok("uint32 max", squill.SQLUint32, uint32(math.MaxUint32))
	ok("uint32 wider go", squill.SQLUint32, uint64(math.MaxUint32))
	bad("uint32 high", squill.SQLUint32, uint64(4_294_967_296), "uint32")

	ok("uint64 max", squill.SQLUint64, uint64(math.MaxUint64))
	bad("uint64 negative", squill.SQLUint64, int64(-1), "uint64")
}

func TestCheckedValueTypes(t *testing.T) {
	tbl := squill.T("t")
	int4 := squill.NewFieldChecked[any](tbl, "c", squill.SQLInt4)

	expectCheckedErr(t, "string in integer column", pg.Default.Select(squill.Raw("1")).From(tbl).Where(int4.Eq("abc")),
		"not an integer", "string")
	expectCheckedErr(t, "nil in integer column", pg.Default.Select(squill.Raw("1")).From(tbl).Where(int4.Eq(nil)),
		"not an integer", "IsNull")
	expectCheckedErr(t, "float in integer column", pg.Default.Select(squill.Raw("1")).From(tbl).Where(int4.Eq(1.5)),
		"not an integer")

	// A named integer kind is still an integer (reflect Kind, not identity).
	type status int32
	named := squill.NewFieldChecked[status](tbl, "s", squill.SQLInt4)
	if _, _, err := pg.Default.Select(squill.Raw("1")).From(tbl).Where(named.Eq(status(-5))).ToSQL(); err != nil {
		t.Errorf("named int kind: %v", err)
	}
	expectCheckedErr(t, "named int negative for unsigned", pg.Default.Select(squill.Raw("1")).From(tbl).Where(
		squill.NewFieldChecked[status](tbl, "s2", squill.SQLUint8).Eq(status(-1))), "out of range", "uint8")
}

func TestCheckedTextDomains(t *testing.T) {
	tbl := squill.T("t")
	v5 := squill.NewFieldChecked[string](tbl, "name", squill.SQLVarchar(5))
	sel := func(f squill.Value[string], x string) interface{ ToSQL() (string, []any, error) } {
		return pg.Default.Select(squill.Raw("1")).From(tbl).Where(f.Eq(x))
	}
	if _, _, err := sel(v5, "abcde").ToSQL(); err != nil {
		t.Errorf("5 chars must fit varchar(5): %v", err)
	}
	expectCheckedErr(t, "varchar too long", sel(v5, "abcdef"),
		`column "name"`, "varchar(5)", "6 characters")
	// Length is counted in runes, not bytes.
	if _, _, err := sel(v5, "ééééé").ToSQL(); err != nil {
		t.Errorf("5 runes must fit varchar(5): %v", err)
	}
	expectCheckedErr(t, "varchar multibyte too long", sel(v5, "éééééé"), "varchar(5)")

	c3 := squill.NewFieldChecked[any](tbl, "code", squill.SQLChar(3))
	if _, _, err := pg.Default.Select(squill.Raw("1")).From(tbl).Where(c3.Eq("abc")).ToSQL(); err != nil {
		t.Errorf("char(3): %v", err)
	}
	expectCheckedErr(t, "char too long", pg.Default.Select(squill.Raw("1")).From(tbl).Where(c3.Eq("abcd")), "char(3)")
	expectCheckedErr(t, "non-text in text column", pg.Default.Select(squill.Raw("1")).From(tbl).Where(c3.Eq(12)),
		"not text")

	bin := squill.NewFieldChecked[[]byte](tbl, "raw", squill.SQLVarchar(4))
	if _, _, err := pg.Default.Select(squill.Raw("1")).From(tbl).Where(bin.Eq([]byte("abcd"))).ToSQL(); err != nil {
		t.Errorf("4 bytes fit varchar(4): %v", err)
	}
	expectCheckedErr(t, "bytes too long", pg.Default.Select(squill.Raw("1")).From(tbl).Where(bin.Eq([]byte("abcde"))),
		"varchar(4)")
}

func TestCheckedPathsValidateEveryBoundValue(t *testing.T) {
	tbl := squill.T("t")
	retry := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)
	bad := int64(5_000_000_000)
	base := func() *squill.SelectBuilder { return pg.Default.Select(squill.Raw("1")).From(tbl) }

	cases := []struct {
		name string
		q    interface{ ToSQL() (string, []any, error) }
	}{
		{"eq", base().Where(retry.Eq(bad))},
		{"ne", base().Where(retry.Ne(bad))},
		{"gt", base().Where(retry.Gt(bad))},
		{"gte", base().Where(retry.Gte(bad))},
		{"lt", base().Where(retry.Lt(bad))},
		{"lte", base().Where(retry.Lte(bad))},
		{"in", base().Where(retry.In(int64(1), bad))},
		{"not in", base().Where(retry.NotIn(bad))},
		{"in chunked", base().Where(retry.InChunked(int64(1), bad))},
		{"between high", base().Where(retry.Between(int64(0), bad))},
		{"between low", base().Where(retry.Between(bad, int64(1)))},
		{"not between", base().Where(retry.NotBetween(int64(0), bad))},
		{"is distinct", base().Where(retry.IsDistinctFrom(bad))},
		{"is not distinct", base().Where(retry.IsNotDistinctFrom(bad))},
	}
	for _, tc := range cases {
		expectCheckedErr(t, tc.name, tc.q, `column "retry"`, "int4", "out of range")
	}
}

func TestCheckedErrorsDoNotLeakValues(t *testing.T) {
	tbl := squill.T("t")
	const secret = "s3cret-value-must-not-appear"
	v5 := squill.NewFieldChecked[string](tbl, "name", squill.SQLVarchar(5))
	q := pg.Default.Select(squill.Raw("1")).From(tbl).Where(v5.Eq(secret))
	_, _, err := q.ToSQL()
	if err == nil {
		t.Fatal("expected length error")
	}
	if strings.Contains(err.Error(), secret) {
		t.Errorf("error leaked the bound value: %v", err)
	}

	retry := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)
	q = pg.Default.Select(squill.Raw("1")).From(tbl).Where(retry.Eq(int64(5_000_000_000)))
	_, _, err = q.ToSQL()
	if err == nil {
		t.Fatal("expected range error")
	}
	if strings.Contains(err.Error(), "5000000000") {
		t.Errorf("error leaked the bound value: %v", err)
	}
}

func TestCheckedInvalidMetadataAndUncheckedUnchanged(t *testing.T) {
	tbl := squill.T("t")
	for _, tc := range []struct {
		name string
		typ  squill.SQLType
		want string
	}{
		{"zero SQLType", squill.SQLType{}, "uninitialized"},
		{"varchar zero", squill.SQLVarchar(0), "positive length"},
		{"char negative", squill.SQLChar(-3), "positive length"},
	} {
		f := squill.NewFieldChecked[any](tbl, "c", tc.typ)
		expectCheckedErr(t, tc.name, pg.Default.Select(squill.Raw("1")).From(tbl).Where(f.Eq(1)), tc.want)
	}

	// Unchecked fields keep binding any representable Go value unchanged.
	u := squill.NewField[int64](tbl, "retry")
	check(t, "unchecked", pg.Default.Select(u).From(tbl).Where(u.Eq(5_000_000_000)),
		`SELECT "t"."retry" FROM "t" WHERE "t"."retry" = $1`, []any{int64(5_000_000_000)})

	// Checked fields render identical SQL/args for a valid value.
	retry := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)
	check(t, "checked valid", pg.Default.Select(retry).From(tbl).Where(retry.Eq(int64(7))),
		`SELECT "t"."retry" FROM "t" WHERE "t"."retry" = $1`, []any{int64(7)})
}
