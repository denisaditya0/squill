package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestOpAndPortableRegexMatch(t *testing.T) {
	check(t, "op binds rhs",
		pg.Default.Select(usersID).From(users).Where(squill.Op(usersID, "=", int64(1))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id" = $1)`, []any{int64(1)})
	check(t, "op expr rhs",
		pg.Default.Select(usersID).From(users).Where(squill.Op(usersID, "<>", squill.Val(int64(2)))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id" <> $1)`, []any{int64(2)})

	check(t, "regex match pg", pg.Default.Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" ~ $1)`, []any{"^a"})
	check(t, "regex not match pg", pg.Default.Select(usersID).From(users).Where(squill.RegexNotMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" !~ $1)`, []any{"^a"})
	check(t, "regex match mysql", mysql.Default.Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		"SELECT `users`.`id` FROM `users` WHERE REGEXP_LIKE(`users`.`name`, ?)", []any{"^a"})
	check(t, "regex not match mysql", mysql.Default.Select(usersID).From(users).Where(squill.RegexNotMatch(usersName, "^a")),
		"SELECT `users`.`id` FROM `users` WHERE NOT REGEXP_LIKE(`users`.`name`, ?)", []any{"^a"})
	check(t, "regex match oracle12", oracle.Default.Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE REGEXP_LIKE("users"."name", :1)`, []any{"^a"})
	check(t, "regex not match oracle11", oracle.V11.Select(usersID).From(users).Where(squill.RegexNotMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE NOT REGEXP_LIKE("users"."name", :1)`, []any{"^a"})
	checkErr(t, "regex match sqlite", sqlite.Default.Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a")),
		squill.FeatureRegexMatch)

	for _, bad := range []string{"= 1 --", "@>; DROP", "|| x", "--", "/*", `~'`} {
		expectErrContains(t, "invalid op "+bad,
			pg.Default.Select(usersID).From(users).Where(squill.Op(usersID, bad, int64(1))),
			"invalid operator token")
	}
}

func TestPGExpressionHelpers(t *testing.T) {
	meta := squill.NewField[string](users, "meta")
	doc := squill.NewField[string](orders, "doc")

	check(t, "pg json get text", pg.Default.Select(pg.JSONGetText(meta, "name")).From(users),
		`SELECT ("users"."meta" ->> $1::text) FROM "users"`, []any{"name"})
	check(t, "pg json get", pg.Default.Select(pg.JSONGet(meta, "profile")).From(users),
		`SELECT ("users"."meta" -> $1::text) FROM "users"`, []any{"profile"})
	check(t, "pg json get idx", pg.Default.Select(pg.JSONGetIdx(doc, 0)).From(orders),
		`SELECT ("orders"."doc" -> $1::integer) FROM "orders"`, []any{0})
	check(t, "pg json path get text", pg.Default.Select(pg.JSONPathGetText(meta, "{a,b}")).From(users),
		`SELECT ("users"."meta" #>> $1::text[]) FROM "users"`, []any{"{a,b}"})
	check(t, "pg json path get", pg.Default.Select(pg.JSONPathGet(meta, "{a,b}")).From(users),
		`SELECT ("users"."meta" #> $1::text[]) FROM "users"`, []any{"{a,b}"})

	check(t, "pg json contains bound",
		pg.Default.Select(usersID).From(users).Where(pg.JSONContains(meta, `{"a":1}`)),
		`SELECT "users"."id" FROM "users" WHERE ("users"."meta" @> $1::jsonb)`, []any{`{"a":1}`})
	check(t, "pg json contains expr",
		pg.Default.Select(usersID).From(users).Where(pg.JSONContains(meta, squill.Raw("other_doc"))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."meta" @> other_doc)`, nil)
	check(t, "pg json path exists",
		pg.Default.Select(usersID).From(users).Where(pg.JSONPathExists(meta, "a")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."meta" ? $1::text)`, []any{"a"})

	check(t, "pg regex helper", pg.Default.Select(usersID).From(users).Where(pg.RegexIMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" ~* $1::text)`, []any{"^a"})
	check(t, "pg regex not imatch helper", pg.Default.Select(usersID).From(users).Where(pg.RegexNotIMatch(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" !~* $1::text)`, []any{"^a"})
	check(t, "pg text search match",
		pg.Default.Select(usersID).From(users).Where(pg.TextSearchMatch(meta, "fat & rat")),
		`SELECT "users"."id" FROM "users" WHERE ("users"."meta" @@ $1::tsquery)`, []any{"fat & rat"})
}

func TestMySQLSQLiteOracleExpressionHelpers(t *testing.T) {
	meta := squill.NewField[string](users, "meta")

	check(t, "mysql json extract", mysql.Default.Select(mysql.JSONExtract(meta, "$.a")).From(users),
		"SELECT JSON_EXTRACT(`users`.`meta`, ?) FROM `users`", []any{"$.a"})
	check(t, "mysql json unquote", mysql.Default.Select(mysql.JSONUnquote(mysql.JSONExtract(meta, "$.a"))).From(users),
		"SELECT JSON_UNQUOTE(JSON_EXTRACT(`users`.`meta`, ?)) FROM `users`", []any{"$.a"})
	check(t, "mysql json contains",
		mysql.Default.Select(usersID).From(users).Where(mysql.JSONContains(meta, `{"a":1}`)),
		"SELECT `users`.`id` FROM `users` WHERE JSON_CONTAINS(`users`.`meta`, ?)", []any{`{"a":1}`})
	check(t, "mysql json overlaps",
		mysql.Default.Select(usersID).From(users).Where(mysql.JSONOverlaps(meta, `{"a":1}`)),
		"SELECT `users`.`id` FROM `users` WHERE JSON_OVERLAPS(`users`.`meta`, ?)", []any{`{"a":1}`})
	check(t, "mysql json set",
		mysql.Default.Select(mysql.JSONSet(meta, "$.a", "v")).From(users),
		"SELECT JSON_SET(`users`.`meta`, ?, ?) FROM `users`", []any{"$.a", "v"})
	check(t, "mysql regexp match",
		mysql.Default.Select(usersID).From(users).Where(mysql.RegexpMatch(usersName, "^a")),
		"SELECT `users`.`id` FROM `users` WHERE REGEXP_LIKE(`users`.`name`, ?)", []any{"^a"})

	check(t, "sqlite json extract", sqlite.Default.Select(sqlite.JSONExtract(meta, "$.a")).From(users),
		`SELECT json_extract("users"."meta", ?) FROM "users"`, []any{"$.a"})
	check(t, "sqlite json set", sqlite.Default.Select(sqlite.JSONSet(meta, "$.a", int64(1))).From(users),
		`SELECT json_set("users"."meta", ?, ?) FROM "users"`, []any{"$.a", int64(1)})
	check(t, "sqlite json type", sqlite.Default.Select(sqlite.JSONType(meta, "$.a")).From(users),
		`SELECT json_type("users"."meta", ?) FROM "users"`, []any{"$.a"})
	check(t, "sqlite json valid", sqlite.Default.Select(usersID).From(users).Where(sqlite.JSONValid(meta)),
		`SELECT "users"."id" FROM "users" WHERE json_valid("users"."meta")`, nil)

	check(t, "oracle regexp like",
		oracle.Default.Select(usersID).From(users).Where(oracle.RegexpLike(usersName, "^a")),
		`SELECT "users"."id" FROM "users" WHERE REGEXP_LIKE("users"."name", :1)`, []any{"^a"})
	check(t, "oracle json value", oracle.Default.Select(oracle.JSONValue(meta, "$.a")).From(users),
		`SELECT JSON_VALUE("users"."meta", '$.a') FROM "users"`, nil)
	check(t, "oracle json query", oracle.Default.Select(oracle.JSONQuery(meta, "$.a")).From(users),
		`SELECT JSON_QUERY("users"."meta", '$.a') FROM "users"`, nil)
	check(t, "oracle json path quote escaping", oracle.Default.Select(oracle.JSONValue(meta, "$.a'b")).From(users),
		`SELECT JSON_VALUE("users"."meta", '$.a''b') FROM "users"`, nil)
}

func TestPGArrayOperators(t *testing.T) {
	check(t, "array contains", pg.Default.Select(usersID).From(users).
		Where(pg.ArrayContains(usersName, squill.Raw(`ARRAY['a']`))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" @> ARRAY['a'])`, nil)

	check(t, "array contained by", pg.Default.Select(usersID).From(users).
		Where(pg.ArrayContainedBy(usersName, squill.Raw(`ARRAY['a','b']`))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" <@ ARRAY['a','b'])`, nil)

	check(t, "array overlaps", pg.Default.Select(usersID).From(users).
		Where(pg.ArrayOverlaps(usersName, squill.Raw(`ARRAY['a','b']`))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."name" && ARRAY['a','b'])`, nil)

	// ANY(array) composes through squill.Any with a raw array expression.
	check(t, "any array", pg.Default.Select(usersID).From(users).
		Where(squill.Any(usersID, "=", squill.Raw("ARRAY[1,2,3]"))),
		`SELECT "users"."id" FROM "users" WHERE "users"."id" = ANY (ARRAY[1,2,3])`, nil)
}
