package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

func TestTypeMapping(t *testing.T) {
	pgN, myN, liteN, o12N, o11N := "postgresql", "mysql", "sqlite", "oracle (12c+)", "oracle (11g)"
	cases := []struct {
		name string
		typ  squill.Type
		want map[string]string
	}{
		{"Bool", squill.Bool, map[string]string{pgN: "BOOLEAN", myN: "BOOLEAN", liteN: "INTEGER", o12N: "NUMBER(1)", o11N: "NUMBER(1)"}},
		{"SmallInt", squill.SmallInt, map[string]string{pgN: "SMALLINT", myN: "SMALLINT", liteN: "INTEGER", o12N: "NUMBER(5)", o11N: "NUMBER(5)"}},
		{"Int32", squill.Int32, map[string]string{pgN: "INTEGER", myN: "INT", liteN: "INTEGER", o12N: "NUMBER(10)", o11N: "NUMBER(10)"}},
		{"BigInt", squill.BigInt, map[string]string{pgN: "BIGINT", myN: "BIGINT", liteN: "INTEGER", o12N: "NUMBER(19)", o11N: "NUMBER(19)"}},
		{"Float64", squill.Float64, map[string]string{pgN: "DOUBLE PRECISION", myN: "DOUBLE", liteN: "REAL", o12N: "BINARY_DOUBLE", o11N: "BINARY_DOUBLE"}},
		{"Decimal(10,2)", squill.Decimal(10, 2), map[string]string{pgN: "NUMERIC(10,2)", myN: "DECIMAL(10,2)", liteN: "NUMERIC(10,2)", o12N: "NUMBER(10,2)", o11N: "NUMBER(10,2)"}},
		{"Text", squill.Text, map[string]string{pgN: "TEXT", myN: "LONGTEXT", liteN: "TEXT", o12N: "CLOB", o11N: "CLOB"}},
		{"Char(10)", squill.Char(10), map[string]string{pgN: "CHAR(10)", myN: "CHAR(10)", liteN: "TEXT", o12N: "CHAR(10)", o11N: "CHAR(10)"}},
		{"VarChar(255)", squill.VarChar(255), map[string]string{pgN: "VARCHAR(255)", myN: "VARCHAR(255)", liteN: "TEXT", o12N: "VARCHAR2(255)", o11N: "VARCHAR2(255)"}},
		{"Bytes", squill.Bytes, map[string]string{pgN: "BYTEA", myN: "BLOB", liteN: "BLOB", o12N: "BLOB", o11N: "BLOB"}},
		{"Date", squill.Date, map[string]string{pgN: "DATE", myN: "DATE", liteN: "TEXT", o12N: "DATE", o11N: "DATE"}},
		{"Timestamp", squill.Timestamp, map[string]string{pgN: "TIMESTAMP", myN: "DATETIME(6)", liteN: "TEXT", o12N: "TIMESTAMP", o11N: "TIMESTAMP"}},
		{"TimestampTZ", squill.TimestampTZ, map[string]string{pgN: "TIMESTAMPTZ", myN: "TIMESTAMP", liteN: "TEXT", o12N: "TIMESTAMP WITH TIME ZONE", o11N: "TIMESTAMP WITH TIME ZONE"}},
		{"UUID", squill.UUID, map[string]string{pgN: "UUID", myN: "CHAR(36)", liteN: "TEXT", o12N: "RAW(16)", o11N: "RAW(16)"}},
		{"JSON", squill.JSON, map[string]string{pgN: "JSONB", myN: "JSON", liteN: "TEXT", o12N: "CLOB", o11N: "CLOB"}},
	}
	for _, tc := range cases {
		for _, d := range squill.BuiltinDialects() {
			got, err := d.RenderType(tc.typ)
			if err != nil {
				t.Errorf("%s on %s: unexpected error: %v", tc.name, d.Name(), err)
				continue
			}
			if got != tc.want[d.Name()] {
				t.Errorf("%s on %s = %q, want %q", tc.name, d.Name(), got, tc.want[d.Name()])
			}
		}
	}

	// NativeType is passed through verbatim on every dialect.
	for _, d := range squill.BuiltinDialects() {
		got, err := d.RenderType(squill.NativeType("numeric(10, 2)"))
		if err != nil || got != "numeric(10, 2)" {
			t.Errorf("NativeType on %s = %q, %v; want raw pass-through", d.Name(), got, err)
		}
	}
}

func TestTypeValidation(t *testing.T) {
	cases := []struct {
		name    string
		typ     squill.Type
		wantErr string
	}{
		{"zero type", squill.Type{}, "unset column type"},
		{"varchar zero", squill.VarChar(0), "VarChar length must be > 0"},
		{"varchar negative", squill.VarChar(-5), "VarChar length must be > 0"},
		{"char zero", squill.Char(0), "Char length must be > 0"},
		{"native array injection", squill.NativeType("text[]; DROP TABLE x"), "invalid native type name"},
		{"native double dot", squill.NativeType("a..b"), "invalid native type name"},
		{"native bad array", squill.NativeType("text[abc]"), "invalid native type name"},
		{"native trailing dot", squill.NativeType("public."), "invalid native type name"},
		{"decimal zero precision", squill.Decimal(0, 0), "Decimal(0,0) requires precision"},
		{"decimal scale > precision", squill.Decimal(5, 6), "Decimal(5,6) requires precision"},
		{"decimal negative scale", squill.Decimal(5, -1), "Decimal(5,-1) requires precision"},
		{"native injection", squill.NativeType("int; DROP TABLE users"), "invalid native type name"},
		{"native empty", squill.NativeType(""), "invalid native type name"},
		{"native quote", squill.NativeType(`"x"`), "invalid native type name"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := pg.Default.Select(squill.CastType[int64](ordersTotal, tc.typ)).From(orders).ToSQL()
			if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %v, want substring %q", err, tc.wantErr)
			}
		})
	}
}

func TestCastType(t *testing.T) {
	check(t, "cast type pg", pg.Default.
		Select(squill.CastType[float64](ordersTotal, squill.Decimal(10, 2))).From(orders),
		`SELECT CAST("orders"."total" AS NUMERIC(10,2)) FROM "orders"`, nil)

	check(t, "cast type mysql", mysql.Default.
		Select(squill.CastType[string](ordersTotal, squill.UUID)).From(orders),
		"SELECT CAST(`orders`.`total` AS CHAR(36)) FROM `orders`", nil)

	check(t, "cast type oracle", oracle.Default.
		Select(squill.CastType[float64](ordersTotal, squill.Decimal(10, 2))).From(orders),
		`SELECT CAST("orders"."total" AS NUMBER(10,2)) FROM "orders"`, nil)

	check(t, "cast type native", pg.Default.
		Select(squill.CastType[string](usersName, squill.NativeType("citext"))).From(users),
		`SELECT CAST("users"."name" AS citext) FROM "users"`, nil)
}
