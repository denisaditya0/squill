package squill_test

import (
	"database/sql/driver"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
)

// Every built-in builder and rawStatement implements RawSQLer.
var (
	_ squill.RawSQLer = (*squill.SelectBuilder)(nil)
	_ squill.RawSQLer = (*squill.InsertBuilder)(nil)
	_ squill.RawSQLer = (*squill.UpdateBuilder)(nil)
	_ squill.RawSQLer = (*squill.DeleteBuilder)(nil)
	_ squill.RawSQLer = (*squill.UnionBuilder)(nil)
	_ squill.RawSQLer = (*squill.ValuesBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateTableBuilder)(nil)
	_ squill.RawSQLer = (*squill.ColumnBuilder)(nil)
	_ squill.RawSQLer = (*squill.ForeignKeyBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateTableAsBuilder)(nil)
	_ squill.RawSQLer = (*squill.DropTableBuilder)(nil)
	_ squill.RawSQLer = (*squill.TruncateBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateIndexBuilder)(nil)
	_ squill.RawSQLer = (*squill.DropIndexBuilder)(nil)
	_ squill.RawSQLer = (*squill.AlterTableBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateViewBuilder)(nil)
	_ squill.RawSQLer = (*squill.DropViewBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateSequenceBuilder)(nil)
	_ squill.RawSQLer = (*squill.DropSequenceBuilder)(nil)
	_ squill.RawSQLer = (*squill.CreateSchemaBuilder)(nil)
	_ squill.RawSQLer = (*squill.DropSchemaBuilder)(nil)
)

func rawSQLOf(t *testing.T, name string, r squill.RawSQLer) string {
	t.Helper()
	got, err := r.ToRawSQL()
	if err != nil {
		t.Fatalf("%s: unexpected error: %v", name, err)
	}
	return got
}

func rawErrContains(t *testing.T, name string, r squill.RawSQLer, want string) {
	t.Helper()
	got, err := r.ToRawSQL()
	if err == nil {
		t.Fatalf("%s: expected error, got SQL %q", name, got)
	}
	if got != "" {
		t.Errorf("%s: error must return no partial SQL, got %q", name, got)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("%s: error %q does not contain %q", name, err, want)
	}
}

type testValuer struct{}

func (testValuer) Value() (driver.Value, error) { return "x", nil }

// externalDialect embeds a Dialect without exposing the unexported literal
// writer, so ToRawSQL must fail closed for it.
type externalDialect struct{ squill.Dialect }

func TestToRawSQLValues(t *testing.T) {
	type tc struct {
		name string
		d    squill.Dialect
		v    any
		want string
	}
	cases := []tc{
		{"pg nil", squill.Postgres, nil, "NULL"},
		{"mysql nil", squill.MySQL, nil, "NULL"},
		{"sqlite nil", squill.SQLite, nil, "NULL"},
		{"oracle nil", squill.Oracle12, nil, "NULL"},
		{"pg true", squill.Postgres, true, "TRUE"},
		{"pg false", squill.Postgres, false, "FALSE"},
		{"mysql true", squill.MySQL, true, "TRUE"},
		{"sqlite false", squill.SQLite, false, "FALSE"},
		{"int", squill.Postgres, int(-7), "-7"},
		{"int8", squill.Postgres, int8(-8), "-8"},
		{"int16", squill.Postgres, int16(16), "16"},
		{"int32", squill.Postgres, int32(-32), "-32"},
		{"int64", squill.Postgres, int64(64), "64"},
		{"uint", squill.Postgres, uint(7), "7"},
		{"uint8", squill.Postgres, uint8(8), "8"},
		{"uint16", squill.Postgres, uint16(16), "16"},
		{"uint32", squill.Postgres, uint32(32), "32"},
		{"uint64", squill.Postgres, uint64(64), "64"},
		{"float32", squill.Postgres, float32(1.5), "1.5"},
		{"float64", squill.Postgres, float64(-2.25), "-2.25"},
		{"string quote", squill.Postgres, "o'brien", "'o''brien'"},
		{"mysql quote", squill.MySQL, "o'brien", "'o''brien'"},
		{"sqlite quote", squill.SQLite, "o'brien", "'o''brien'"},
		{"oracle quote", squill.Oracle12, "o'brien", "'o''brien'"},
		{"mysql backslash", squill.MySQL, `a\b`, `'a\\b'`},
		{"sqlite backslash", squill.SQLite, `a\b`, `'a\b'`},
		{"oracle backslash", squill.Oracle12, `a\b`, `'a\b'`},
		{"pg unicode", squill.Postgres, "İstanbul", "'İstanbul'"},
		{"mysql ascii", squill.MySQL, "plain", "'plain'"},
		{"pg bytes", squill.Postgres, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}, `E'\\x00deadbeef'::bytea`},
		{"mysql bytes", squill.MySQL, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}, `X'00deadbeef'`},
		{"sqlite bytes", squill.SQLite, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}, `X'00deadbeef'`},
		{"oracle bytes", squill.Oracle12, []byte{0x00, 0xde, 0xad, 0xbe, 0xef}, `HEXTORAW('00deadbeef')`},
		{"pg empty bytes", squill.Postgres, []byte{}, `E'\\x'::bytea`},
		{"mysql empty bytes", squill.MySQL, []byte{}, `X''`},
		{"sqlite empty bytes", squill.SQLite, []byte{}, `X''`},
		{"oracle empty bytes", squill.Oracle12, []byte{}, `HEXTORAW('')`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			stmt := squill.New(c.d).RawSQL("SELECT ?", c.v)
			got, err := squill.ToRawSQL(stmt)
			if err != nil {
				t.Fatalf("RawSQL: %v", err)
			}
			if want := "SELECT " + c.want; got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	var nilBytes []byte
	if got, err := squill.ToRawSQL(squill.New(squill.Postgres).RawSQL("SELECT ?", nilBytes)); err != nil || got != "SELECT NULL" {
		t.Errorf("typed nil []byte = %q, %v; want SELECT NULL", got, err)
	}

	bad := []struct {
		name string
		d    squill.Dialect
		v    any
		want string
	}{
		{"oracle12 bool", squill.Oracle12, true, "boolean"},
		{"oracle11 bool", squill.Oracle11, false, "boolean"},
		{"time", squill.Postgres, time.Unix(0, 0).UTC(), "time.Time"},
		{"string slice", squill.Postgres, []string{"a"}, "[]string"},
		{"struct", squill.Postgres, struct{}{}, "struct"},
		{"valuer", squill.Postgres, testValuer{}, "testValuer"},
		{"nan", squill.Postgres, math.NaN(), "non-finite"},
		{"inf", squill.MySQL, math.Inf(1), "non-finite"},
		{"nul", squill.Postgres, "a\x00b", "NUL"},
		{"pg backslash", squill.Postgres, `a\b`, "backslash"},
		{"mysql non-ascii", squill.MySQL, "İ", "ASCII"},
	}
	for _, c := range bad {
		t.Run("error/"+c.name, func(t *testing.T) {
			stmt := squill.New(c.d).RawSQL("SELECT ?", c.v)
			got, err := squill.ToRawSQL(stmt)
			if err == nil {
				t.Fatalf("expected error, got %q", got)
			}
			if got != "" {
				t.Errorf("error returned partial SQL %q", got)
			}
			if !strings.Contains(err.Error(), c.want) {
				t.Errorf("error %q does not contain %q", err, c.want)
			}
			if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "a\\b") {
				t.Errorf("error leaked the value: %q", err)
			}
		})
	}
}

func TestToRawSQLQueries(t *testing.T) {
	pg := squill.New(squill.Postgres)
	my := squill.New(squill.MySQL)
	sq := squill.New(squill.SQLite)
	or := squill.New(squill.Oracle12)

	if got, want := rawSQLOf(t, "pg select", pg.Select(usersID).From(users).
		Where(usersID.Eq(int64(7)), usersName.Eq("o'brien"), usersActive.Eq(true))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = 7 AND "users"."name" = 'o''brien' AND "users"."active" = TRUE`; got != want {
		t.Errorf("pg select\n got: %s\nwant: %s", got, want)
	}
	if got, want := rawSQLOf(t, "mysql select", my.Select(usersID).From(users).
		Where(usersID.Eq(int64(7)), usersName.Eq("o'brien"), usersActive.Eq(true))),
		"SELECT `users`.`id` FROM `users` WHERE `users`.`id` = 7 AND `users`.`name` = 'o''brien' AND `users`.`active` = TRUE"; got != want {
		t.Errorf("mysql select\n got: %s\nwant: %s", got, want)
	}
	if got, want := rawSQLOf(t, "sqlite select", sq.Select(usersID).From(users).
		Where(usersID.Eq(int64(7)), usersActive.Eq(false))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = 7 AND "users"."active" = FALSE`; got != want {
		t.Errorf("sqlite select\n got: %s\nwant: %s", got, want)
	}
	if got, want := rawSQLOf(t, "oracle select", or.Select(usersID).From(users).
		Where(usersID.Eq(int64(7)), usersName.Eq("o'brien"))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = 7 AND "users"."name" = 'o''brien'`; got != want {
		t.Errorf("oracle select\n got: %s\nwant: %s", got, want)
	}

	// Pagination renders inside a sub-context; literal mode must survive it.
	if got, want := rawSQLOf(t, "pg paginated", pg.Select(usersID).From(users).
		Where(usersName.Eq("a'b")).Limit(2).Offset(3)),
		`SELECT "users"."id" FROM "users" WHERE "users"."name" = 'a''b' LIMIT 2 OFFSET 3`; got != want {
		t.Errorf("pg paginated\n got: %s\nwant: %s", got, want)
	}
	if got := rawSQLOf(t, "oracle11 paginated", squill.New(squill.Oracle11).
		Select(usersID).From(users).Where(usersName.Eq("a'b")).Limit(2).Offset(3)); !strings.Contains(got, `'a''b'`) || strings.Contains(got, ":1") {
		t.Errorf("oracle11 paginated = %s", got)
	}

	// Shared binds inline at every occurrence rather than emitting a placeholder.
	p := squill.Param(int64(5))
	if got, want := rawSQLOf(t, "shared param", pg.Select(usersID).From(users).
		Where(squill.Or(usersID.LtExpr(p), usersID.GtExpr(p)))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" < 5 OR "users"."id" > 5`; got != want {
		t.Errorf("shared param\n got: %s\nwant: %s", got, want)
	}

	if got, want := rawSQLOf(t, "optional eq", pg.Select(usersID).From(users).
		Where(squill.OptionalEq(usersName, "bob"))),
		`SELECT "users"."id" FROM "users" WHERE ('bob' = '' OR "users"."name" = 'bob')`; got != want {
		t.Errorf("optional eq\n got: %s\nwant: %s", got, want)
	}
	if got := rawSQLOf(t, "optional ilike", pg.Select(usersID).From(users).
		Where(squill.OptionalILikePrefix(usersName, "Bob"))); !strings.Contains(got, `'Bob' = ''`) || !strings.Contains(got, `'Bob%'`) || strings.Contains(got, "$1") {
		t.Errorf("optional ilike = %s", got)
	}

	// Nested subquery and CTE.
	if got, want := rawSQLOf(t, "nested", pg.Select(usersID).From(users).
		Where(usersID.InQuery(pg.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(10)))))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" IN (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > 10)`; got != want {
		t.Errorf("nested\n got: %s\nwant: %s", got, want)
	}
	cte := pg.With("big_orders", pg.Select(ordersUserID).From(orders).Where(ordersTotal.Gt(int64(100))))
	if got, want := rawSQLOf(t, "cte", pg.Select(usersID).From(users).Where(usersActive.Eq(true)).With(cte)),
		`WITH "big_orders" AS (SELECT "orders"."user_id" FROM "orders" WHERE "orders"."total" > 100) SELECT "users"."id" FROM "users" WHERE "users"."active" = TRUE`; got != want {
		t.Errorf("cte\n got: %s\nwant: %s", got, want)
	}

	// UNION, upsert, update, delete and DDL.
	if got := rawSQLOf(t, "union", pg.UnionAll(
		pg.Select(usersID).From(users).Where(usersName.Eq("a")),
		pg.Select(usersID).From(users).Where(usersName.Eq("b")),
	)); got != `SELECT "users"."id" FROM "users" WHERE "users"."name" = 'a' UNION ALL SELECT "users"."id" FROM "users" WHERE "users"."name" = 'b'` {
		t.Errorf("union = %s", got)
	}
	if got, want := rawSQLOf(t, "upsert", pg.InsertInto(users).Columns("email", "name").
		Values("a@x", "A").OnConflict("email").DoUpdate("name")),
		`INSERT INTO "users" ("email", "name") VALUES ('a@x', 'A') ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`; got != want {
		t.Errorf("upsert\n got: %s\nwant: %s", got, want)
	}
	if got, want := rawSQLOf(t, "update", pg.Update(users).Set("name", "bob").Where(usersID.Eq(int64(1)))),
		`UPDATE "users" SET "name" = 'bob' WHERE "users"."id" = 1`; got != want {
		t.Errorf("update\n got: %s\nwant: %s", got, want)
	}
	if got, want := rawSQLOf(t, "delete", pg.DeleteFrom(users).Where(usersID.Eq(int64(1)))),
		`DELETE FROM "users" WHERE "users"."id" = 1`; got != want {
		t.Errorf("delete\n got: %s\nwant: %s", got, want)
	}
	ddl := pg.CreateTable("t").Column("id", squill.BigInt).PrimaryKey()
	ddlSQL, _, err := ddl.ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	if got := rawSQLOf(t, "ddl", ddl); got != ddlSQL {
		t.Errorf("ddl raw = %s, want %s", got, ddlSQL)
	}
}

func TestToRawSQLRawAndPlaceholderLookalikes(t *testing.T) {
	pg := squill.New(squill.Postgres)
	stmt := pg.RawSQL("SELECT ?? AS q, ? AS v, ? AS w, ? AS x, ? AS y", "$1", "?", "??", "'quoted'")
	got, err := squill.ToRawSQL(stmt)
	if err != nil {
		t.Fatal(err)
	}
	want := `SELECT ? AS q, '$1' AS v, '?' AS w, '??' AS x, '''quoted''' AS y`
	if got != want {
		t.Errorf("raw lookalikes\n got: %s\nwant: %s", got, want)
	}

	if got, err := rawSQLOfErr(pg.Select(squill.Raw("? + ?", 1, 2))); err != nil || got != "SELECT 1 + 2" {
		t.Errorf("raw expr = %q, %v", got, err)
	}

	// Mismatched Raw placeholders still fail closed in literal mode.
	if got, err := squill.ToRawSQL(pg.RawSQL("SELECT ?", 1, 2)); err == nil || got != "" {
		t.Errorf("extra Raw arg: got %q, err %v; want error and no SQL", got, err)
	}
	if got, err := squill.ToRawSQL(pg.RawSQL("SELECT ?", 1)); err != nil || got != "SELECT 1" {
		t.Errorf("single Raw arg = %q, %v", got, err)
	}
}

func rawSQLOfErr(r squill.RawSQLer) (string, error) { return r.ToRawSQL() }

func TestToRawSQLHelperAndFailClosedDialects(t *testing.T) {
	pg := squill.New(squill.Postgres)
	q := pg.Select(usersID).From(users).Where(usersName.Eq("a"))
	direct, err := q.ToRawSQL()
	if err != nil {
		t.Fatal(err)
	}
	if via, err := squill.ToRawSQL(q); err != nil || via != direct {
		t.Errorf("ToRawSQL helper = %q, %v; want %q", via, err, direct)
	}
	if got, err := squill.ToRawSQL(nil); err == nil || got != "" {
		t.Errorf("nil statement: got %q, err %v", got, err)
	}
	if got, err := squill.ToRawSQL(externalStatement{}); err == nil || got != "" || !strings.Contains(err.Error(), "does not support literal") {
		t.Errorf("external statement: got %q, err %v", got, err)
	}
	if got, err := (&squill.SelectBuilder{}).ToRawSQL(); err == nil || got != "" || !strings.Contains(err.Error(), "no dialect") {
		t.Errorf("zero builder: got %q, err %v", got, err)
	}

	custom := customDialect(t, nil)
	cq := squill.New(custom).Select(usersID).From(users).Where(usersName.Eq("a"))
	if got, err := cq.ToRawSQL(); err == nil || got != "" || !strings.Contains(err.Error(), "does not support literal") {
		t.Errorf("custom dialect: got %q, err %v", got, err)
	}

	ext := externalDialect{squill.Postgres}
	eq := squill.New(ext).Select(usersID).From(users).Where(usersName.Eq("a"))
	if got, err := eq.ToRawSQL(); err == nil || got != "" || !strings.Contains(err.Error(), "does not support literal") {
		t.Errorf("external dialect: got %q, err %v", got, err)
	}
}

func TestToRawSQLLimitsAndBudgets(t *testing.T) {
	oracle := squill.New(squill.Oracle12)

	// Oracle SQL text is capped at 64 KB in literal mode.
	long := oracle.RawSQL("SELECT ?", strings.Repeat("a", 70000))
	if got, err := squill.ToRawSQL(long); err == nil || got != "" || !strings.Contains(err.Error(), "65536") {
		t.Errorf("oracle text limit: got %q, err %v", got, err)
	}
	if got, err := squill.ToRawSQL(oracle.RawSQL("SELECT ?", strings.Repeat("a", 100))); err != nil || !strings.HasPrefix(got, "SELECT 'aaa") {
		t.Errorf("small oracle literal = %q, %v", got, err)
	}

	// Literal mode has no binds, so the statement bind budget does not apply.
	sqlite := squill.New(squill.SQLite)
	vals := int64Range(32767)
	over := sqlite.Select(usersID).From(users).Where(usersID.In(vals...))
	if _, _, err := over.ToSQL(); err == nil || !strings.Contains(err.Error(), "32766") {
		t.Fatalf("SQLite ToSQL over bind budget: err = %v, want budget error", err)
	}
	got, err := over.ToRawSQL()
	if err != nil {
		t.Fatalf("SQLite ToRawSQL over bind budget: %v", err)
	}
	if !strings.Contains(got, "32767") || strings.Contains(got, "?") {
		t.Errorf("SQLite literal IN list malformed")
	}

	// The IN-list expression cap is a server grammar limit and still applies.
	tooMany := oracle.Select(usersID).From(users).Where(usersID.In(int64Range(1001)...))
	rawErrContains(t, "oracle IN list", tooMany, "InChunked")
	chunked := rawSQLOf(t, "oracle InChunked", oracle.Select(usersID).From(users).Where(usersID.InChunked(int64Range(1001)...)))
	if n := strings.Count(chunked, " IN ("); n != 2 {
		t.Errorf("InChunked literal mode lists = %d, want 2: %s", n, chunked)
	}
}
