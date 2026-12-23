package squill_test

import (
	"math"
	"strconv"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

// A backslash followed by a quote is the classic MySQL literal breakout when
// only quotes are doubled: under MySQL's default backslash-escape mode the
// doubled quote is consumed as an escaped quote and the literal terminates
// early. MySQL must therefore also double backslashes.
const breakoutPayload = `\'; DROP TABLE users; -- `

func TestStringLiteralEscapingDDLDefault(t *testing.T) {
	dbt := func(d squill.Dialect) query {
		return squill.New(d).CreateTable("notes").Column("body", squill.Text).Default(breakoutPayload)
	}

	// SQLite and Oracle treat backslash literally, so only single quotes are
	// doubled. PostgreSQL inline literals reject backslash outright: with
	// standard_conforming_strings=off the closing quote could be escaped, and
	// the builder cannot know the server setting.
	pgSafeSQL := `CREATE TABLE "notes" ("body" TEXT DEFAULT 'x''y')`
	check(t, "pg string default", squill.New(squill.Postgres).
		CreateTable("notes").Column("body", squill.Text).Default("x'y"), pgSafeSQL, nil)
	expectErrContains(t, "pg backslash literal rejected", dbt(squill.Postgres), "backslash")
	pgSQL := `CREATE TABLE "notes" ("body" TEXT DEFAULT '\''; DROP TABLE users; -- ')`
	check(t, "sqlite string default", dbt(squill.SQLite), pgSQL, nil)
	oracleSQL := `CREATE TABLE "notes" ("body" CLOB DEFAULT '\''; DROP TABLE users; -- ')`
	check(t, "oracle12 string default", dbt(squill.Oracle12), oracleSQL, nil)
	check(t, "oracle11 string default", dbt(squill.Oracle11), oracleSQL, nil)

	// MySQL doubles backslashes as well as quotes.
	mysqlSQL := "CREATE TABLE `notes` (`body` LONGTEXT DEFAULT '\\\\''; DROP TABLE users; -- ')"
	check(t, "mysql string default", dbt(squill.MySQL), mysqlSQL, nil)

	// A trailing backslash must not escape the closing quote.
	expectErrContains(t, "pg trailing backslash", pg.Default.CreateTable("notes").Column("body", squill.Text).Default(`abc\`),
		"backslash")
	check(t, "mysql trailing backslash", mysql.Default.CreateTable("notes").Column("body", squill.Text).Default(`abc\`),
		"CREATE TABLE `notes` (`body` LONGTEXT DEFAULT 'abc\\\\')", nil)
}

func TestStringLiteralEscapingStringAgg(t *testing.T) {
	// PostgreSQL/SQLite bind the separator; MySQL/Oracle inline a literal.
	check(t, "string_agg separator pg bound",
		pg.Default.Select(squill.StringAgg(usersName, breakoutPayload)).From(users),
		`SELECT STRING_AGG("users"."name", $1) FROM "users"`, []any{breakoutPayload})
	check(t, "string_agg separator sqlite bound",
		sqlite.Default.Select(squill.StringAgg(usersName, breakoutPayload)).From(users),
		`SELECT GROUP_CONCAT("users"."name", ?) FROM "users"`, []any{breakoutPayload})
	check(t, "string_agg separator mysql escaped",
		mysql.Default.Select(squill.StringAgg(usersName, breakoutPayload)).From(users),
		"SELECT GROUP_CONCAT(`users`.`name` SEPARATOR '\\\\''; DROP TABLE users; -- ') FROM `users`", nil)
	check(t, "string_agg separator oracle escaped",
		oracle.Default.Select(squill.StringAgg(usersName, breakoutPayload)).From(users),
		`SELECT LISTAGG("users"."name", '\''; DROP TABLE users; -- ') WITHIN GROUP (ORDER BY NULL) FROM "users"`, nil)
}

func TestStringLiteralRejectsNULAndNonFinite(t *testing.T) {
	for _, d := range []struct {
		name string
		db   *squill.DB
	}{
		{"postgres", pg.Default},
		{"mysql", mysql.Default},
		{"sqlite", sqlite.Default},
		{"oracle", oracle.Default},
	} {
		expectErrContains(t, d.name+" NUL default",
			d.db.CreateTable("notes").Column("body", squill.Text).Default("a\x00b"), "NUL")
	}

	// MySQL/Oracle inline the separator as a string literal; PostgreSQL and
	// SQLite bind it as a parameter (the driver/database handles NUL).
	for _, d := range []struct {
		name string
		db   *squill.DB
	}{
		{"mysql", mysql.Default},
		{"oracle", oracle.Default},
	} {
		expectErrContains(t, d.name+" NUL separator",
			d.db.Select(squill.StringAgg(usersName, "a\x00b")).From(users), "NUL")
	}

	for _, d := range []*squill.DB{pg.Default, mysql.Default, sqlite.Default, oracle.Default} {
		expectErrContains(t, "NaN default",
			d.CreateTable("notes").Column("n", squill.Float64).Default(math.NaN()), "non-finite")
		expectErrContains(t, "Inf default",
			d.CreateTable("notes").Column("n", squill.Float64).Default(math.Inf(1)), "non-finite")
		expectErrContains(t, "float32 Inf default",
			d.CreateTable("notes").Column("n", squill.Float64).Default(float32(math.Inf(-1))), "non-finite")
	}
}

func TestIdentifierQuotingWithEmbeddedQuoteChars(t *testing.T) {
	// PostgreSQL/SQLite/Oracle: double quotes inside identifiers are doubled.
	weird := squill.T(`we"ird\name`)
	col := squill.NewField[string](weird, `c"ol`)
	check(t, "pg identifier with quote", pg.Default.Select(col).From(weird),
		`SELECT "we""ird\name"."c""ol" FROM "we""ird\name"`, nil)

	aliased := weird.As(`a"lias`)
	check(t, "pg alias with quote", pg.Default.Select(aliased.Col(`c"ol`)).From(aliased),
		`SELECT "a""lias"."c""ol" FROM "we""ird\name" AS "a""lias"`, nil)

	check(t, "oracle identifier with quote", oracle.Default.Select(col).From(weird),
		`SELECT "we""ird\name"."c""ol" FROM "we""ird\name"`, nil)
	check(t, "sqlite identifier with quote", sqlite.Default.Select(col).From(weird),
		`SELECT "we""ird\name"."c""ol" FROM "we""ird\name"`, nil)

	// MySQL: backticks inside identifiers are doubled; double quotes are plain
	// characters (no escaping needed).
	mweird := squill.T("we`ird\\name")
	mcol := squill.NewField[string](mweird, "c`ol")
	check(t, "mysql identifier with backtick", mysql.Default.Select(mcol).From(mweird),
		"SELECT `we``ird\\name`.`c``ol` FROM `we``ird\\name`", nil)
	dq := squill.T(`a"b`)
	check(t, "mysql identifier with dquote", mysql.Default.Select(dq.Col("c")).From(dq),
		"SELECT `a\"b`.`c` FROM `a\"b`", nil)
}

// bracketDialect is a custom Dialect that does not implement squill's optional
// internal fast-path interfaces, exercising the Quote/Placeholder fallback and
// the fallback string-literal encoder.
type bracketDialect struct{ squill.Dialect }

func (bracketDialect) Quote(ident string) string {
	out := "["
	for i := 0; i < len(ident); i++ {
		if ident[i] == ']' {
			out += "]]"
		} else {
			out += ident[i : i+1]
		}
	}
	return out + "]"
}

func (bracketDialect) Placeholder(n int) string { return "@" + strconv.Itoa(n) }

func TestCustomDialectFallbackPaths(t *testing.T) {
	db := squill.New(bracketDialect{squill.Postgres})
	check(t, "custom dialect quote/placeholder",
		db.Select(usersID, usersName).From(users).Where(usersName.IsDistinctFrom("x")),
		"SELECT [users].[id], [users].[name] FROM [users] WHERE [users].[name] IS DISTINCT FROM @1",
		[]any{"x"})

	check(t, "custom dialect literal fallback",
		db.CreateTable("notes").Column("body", squill.Text).Default("it's"),
		"CREATE TABLE [notes] ([body] TEXT DEFAULT 'it''s')", nil)

	check(t, "custom dialect pagination fallback",
		db.Select(usersID).From(users).Limit(5).Offset(10),
		"SELECT [users].[id] FROM [users] LIMIT 5 OFFSET 10", nil)
}

func TestRawChunkedPlaceholders(t *testing.T) {
	check(t, "raw literal ?? adjacent to placeholder", pg.Default.Select(squill.Raw("a ?? b = ?", 1)).From("t"),
		`SELECT a ? b = $1 FROM t`, []any{1})
	check(t, "raw trailing literal ??", pg.Default.Select(squill.Raw("a ??")).From("t"),
		`SELECT a ? FROM t`, nil)
	check(t, "raw no placeholder", mysql.Default.Select(squill.Raw("NOW()")).From("t"),
		"SELECT NOW() FROM t", nil)
	check(t, "raw several placeholders sqlite", sqlite.Default.Select(squill.Raw("x = ? OR y = ? OR z = ?", 1, 2, 3)).From("t"),
		`SELECT x = ? OR y = ? OR z = ? FROM t`, []any{1, 2, 3})
	check(t, "raw oracle numbered", oracle.Default.Select(squill.Raw("x = ? OR y = ?", 1, 2)).From("t"),
		`SELECT x = :1 OR y = :2 FROM t`, []any{1, 2})

	expectErrContains(t, "raw missing arg", pg.Default.Select(squill.Raw("x = ? OR y = ?", 1)).From("t"), "placeholder #2")
	expectErrContains(t, "raw extra arg", pg.Default.Select(squill.Raw("x = 1", 1)).From("t"), "only 0 placeholder")
	expectErrContains(t, "raw extra arg with placeholder", pg.Default.Select(squill.Raw("x = ?", 1, 2)).From("t"), "only 1 placeholder")
}

func TestForeignKeyReferenceRejectsBoundParams(t *testing.T) {
	// DDL cannot bind parameters; a bound reference table must fail closed like
	// any other DDL expression (string refTable remains the raw-SQL constant path).
	q := pg.Default.CreateTable("orders").
		Column("id", squill.Int32).Table().
		ForeignKey([]string{"id"}, squill.Val("users"), "id")
	expectErrContains(t, "create table fk bind rejected", q, "DDL expression cannot contain bound parameters")

	alt := pg.Default.AlterTable("orders").
		AddForeignKey("fk", []string{"id"}, squill.Val("users"), "id")
	expectErrContains(t, "alter table fk bind rejected", alt, "DDL expression cannot contain bound parameters")

	check(t, "table fk still renders", pg.Default.CreateTable("orders").
		Column("id", squill.Int32).Table().
		ForeignKey([]string{"id"}, users, "id"),
		`CREATE TABLE "orders" ("id" INTEGER, FOREIGN KEY ("id") REFERENCES "users" ("id"))`, nil)
}
