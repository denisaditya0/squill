package squill_test

import (
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// 2.10: a plain Go value (including a string) is bound by Cast/CastType; SQL
// only renders when it is explicitly an Expr such as Raw.
func TestCastBindsValues(t *testing.T) {
	check(t, "cast string value",
		pg.Default.Select(squill.Cast[time.Time]("2026-01-02", "timestamp")),
		`SELECT CAST($1 AS timestamp)`, []any{"2026-01-02"})

	// Injection-shaped input stays a parameter, never SQL text.
	evil := "2026-01-02); DROP TABLE users --"
	sql, args, err := pg.Default.Select(squill.Cast[time.Time](evil, "timestamp")).ToSQL()
	if err != nil {
		t.Fatalf("evil cast: %v", err)
	}
	if strings.Contains(sql, "DROP TABLE") || !strings.Contains(sql, "CAST($1 AS timestamp)") {
		t.Errorf("string input leaked into SQL: %s", sql)
	}
	if len(args) != 1 || args[0] != evil {
		t.Errorf("args = %#v, want the bound string", args)
	}

	// Other scalar kinds bind too (previously they were invalid expressions).
	check(t, "cast int",
		pg.Default.Select(squill.Cast[int64](int64(7), "bigint")),
		`SELECT CAST($1 AS bigint)`, []any{int64(7)})
	check(t, "cast bool",
		pg.Default.Select(squill.Cast[bool](true, "boolean")),
		`SELECT CAST($1 AS boolean)`, []any{true})

	// Explicit SQL still renders as SQL.
	check(t, "cast raw",
		pg.Default.Select(squill.Cast[time.Time](squill.Raw("now()"), "timestamp")),
		`SELECT CAST(now() AS timestamp)`, nil)

	// CastType follows the same rule.
	sql, args, err = pg.Default.Select(squill.CastType[string]("abc", squill.Text)).ToSQL()
	if err != nil {
		t.Fatalf("castType: %v", err)
	}
	if !strings.HasPrefix(sql, "SELECT CAST($1 AS ") || strings.Contains(sql, "abc") {
		t.Errorf("CastType did not bind the string: %s", sql)
	}
	if len(args) != 1 || args[0] != "abc" {
		t.Errorf("CastType args = %#v", args)
	}
}

// 2.11: Op parenthesises compound operands that do not parenthesise themselves,
// so a predicate or IN/LIKE/NOT operand cannot become a chained comparison.
func TestOpParenthesisesCompoundOperands(t *testing.T) {
	pgDB := squill.New(squill.Postgres)

	check(t, "op predicate operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(usersID.Eq(int64(1)), "=", true)),
		`SELECT "users"."id" FROM "users" WHERE (("users"."id" = $1) = $2)`, []any{int64(1), true})

	check(t, "op like operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(usersName.Like("a%"), "=", true)),
		`SELECT "users"."id" FROM "users" WHERE (("users"."name" LIKE $1) = $2)`, []any{"a%", true})

	check(t, "op in operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(usersID.In(int64(1), int64(2)), "=", true)),
		`SELECT "users"."id" FROM "users" WHERE (("users"."id" IN ($1, $2)) = $3)`,
		[]any{int64(1), int64(2), true})

	check(t, "op is null operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(usersName.IsNull(), "=", true)),
		`SELECT "users"."id" FROM "users" WHERE (("users"."name" IS NULL) = $1)`, []any{true})

	check(t, "op not operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(squill.Not(usersID.Eq(int64(1))), "=", true)),
		`SELECT "users"."id" FROM "users" WHERE ((NOT ("users"."id" = $1)) = $2)`, []any{int64(1), true})

	// Atomic operands and self-parenthesising nodes keep their exact SQL.
	check(t, "op atomic operand",
		pgDB.Select(usersID).From(users).Where(squill.Op(usersID, "=", int64(1))),
		`SELECT "users"."id" FROM "users" WHERE ("users"."id" = $1)`, []any{int64(1)})
	check(t, "op nested op unchanged",
		pgDB.Select(usersID).From(users).Where(squill.Op(squill.Op(usersID, "+", int64(1)), "*", int64(2))),
		`SELECT "users"."id" FROM "users" WHERE (("users"."id" + $1) * $2)`, []any{int64(1), int64(2)})
	check(t, "op arithmetic value unchanged",
		pgDB.Select(usersID).From(users).Where(squill.Op(squill.Add(usersID, squill.Val(int64(1))), "*", int64(2))),
		`SELECT "users"."id" FROM "users" WHERE (("users"."id" + $1) * $2)`, []any{int64(1), int64(2)})

	// CondList wraps as one operand inside Op.
	sql, _, err := pgDB.Select(usersID).From(users).
		Where(squill.Op(squill.Or(usersActive, usersID.Eq(int64(1))), "=", true)).ToSQL()
	if err != nil {
		t.Fatalf("op or operand: %v", err)
	}
	if !strings.Contains(sql, `WHERE (("users"."active" OR "users"."id" = $1) = $2)`) {
		t.Errorf("Or operand is not parenthesised: %s", sql)
	}
}
