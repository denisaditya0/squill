package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

// TestOrGroupInAndChainIsParenthesized guards SQL precedence: an OR group
// passed as one item of an AND chain must be wrapped, otherwise "a AND b OR c"
// parses as "(a AND b) OR c" and the query returns the wrong rows.
func TestOrGroupInAndChainIsParenthesized(t *testing.T) {
	orGroup := func() squill.Expr {
		return squill.Or(usersName.Eq("a"), usersName.Eq("b"))
	}

	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "select where, group after a condition",
			stmt: pg.Default.Select(usersID).From(users).
				Where(usersActive.Eq(true), orGroup()),
			want: `SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 AND ("users"."name" = $2 OR "users"."name" = $3)`,
		},
		{
			name: "select where, group in the middle",
			stmt: pg.Default.Select(usersID).From(users).
				Where(usersActive.Eq(true), orGroup(), usersEmail.Eq("a@b.c")),
			want: `SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 AND ("users"."name" = $2 OR "users"."name" = $3) AND "users"."email" = $4`,
		},
		{
			name: "having",
			stmt: pg.Default.Select(usersName, squill.Count(usersID)).From(users).GroupBy(usersName).
				Having(squill.Count(usersID).Gt(int64(1)), orGroup()),
			want: `SELECT "users"."name", COUNT("users"."id") FROM "users" GROUP BY "users"."name" HAVING COUNT("users"."id") > $1 AND ("users"."name" = $2 OR "users"."name" = $3)`,
		},
		{
			name: "update where",
			stmt: pg.Default.Update(users).Set("name", "x").
				Where(usersActive.Eq(true), orGroup()),
			want: `UPDATE "users" SET "name" = $1 WHERE "users"."active" = $2 AND ("users"."name" = $3 OR "users"."name" = $4)`,
		},
		{
			name: "delete where",
			stmt: pg.Default.DeleteFrom(users).
				Where(usersActive.Eq(true), orGroup()),
			want: `DELETE FROM "users" WHERE "users"."active" = $1 AND ("users"."name" = $2 OR "users"."name" = $3)`,
		},
		{
			name: "upsert update where",
			stmt: pg.Default.InsertInto(users).Columns("email").Values("a@b.c").
				OnConflict("email").DoUpdate("email").Where(orGroup()),
			want: `INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT ("email") DO UPDATE SET "email" = EXCLUDED."email" WHERE "users"."name" = $2 OR "users"."name" = $3`,
		},
		{
			name: "nested OR containing AND",
			stmt: pg.Default.Select(usersID).From(users).
				Where(usersActive.Eq(true), squill.Or(squill.And(usersEmail.Eq("e"), usersName.Eq("a")), usersName.Eq("b"))),
			want: `SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 AND (("users"."email" = $2 AND "users"."name" = $3) OR "users"."name" = $4)`,
		},
		{
			name: "mysql placeholders",
			stmt: mysql.Default.Select(usersID).From(users).
				Where(usersActive.Eq(true), orGroup()),
			want: "SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? AND (`users`.`name` = ? OR `users`.`name` = ?)",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := tc.stmt.ToSQL()
			if err != nil {
				t.Fatalf("ToSQL: %v", err)
			}
			if got != tc.want {
				t.Errorf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}

// TestAndChainWithoutOrGroupStaysBare pins the other half: no redundant
// parentheses are added for AND groups or for a lone OR group.
func TestAndChainWithoutOrGroupStaysBare(t *testing.T) {
	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "lone OR group",
			stmt: pg.Default.Select(usersID).From(users).
				Where(squill.Or(usersName.Eq("a"), usersName.Eq("b"))),
			want: `SELECT "users"."id" FROM "users" WHERE "users"."name" = $1 OR "users"."name" = $2`,
		},
		{
			name: "nested AND group is associative",
			stmt: pg.Default.Select(usersID).From(users).
				Where(squill.And(usersActive.Eq(true), usersEmail.Eq("a@b.c")), usersName.Eq("a")),
			want: `SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 AND "users"."email" = $2 AND "users"."name" = $3`,
		},
		{
			name: "NOT around an OR group",
			stmt: pg.Default.Select(usersID).From(users).
				Where(squill.Not(squill.Or(usersName.Eq("a"), usersName.Eq("b")))),
			want: `SELECT "users"."id" FROM "users" WHERE NOT ("users"."name" = $1 OR "users"."name" = $2)`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, _, err := tc.stmt.ToSQL()
			if err != nil {
				t.Fatalf("ToSQL: %v", err)
			}
			if got != tc.want {
				t.Errorf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}

// TestPartialIndexPredicateParenthesizesOrGroup covers the DDL path, which
// renders conditions with its own writer (and rejects bound parameters).
func TestPartialIndexPredicateParenthesizesOrGroup(t *testing.T) {
	stmt := pg.Default.CreateIndex("users_active_name").On("users").
		Columns("active").
		Where(
			squill.Raw(`"users"."active"`),
			squill.Or(squill.Raw(`"users"."name" = 'a'`), squill.Raw(`"users"."name" = 'b'`)),
		)
	got, _, err := stmt.ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	if !strings.Contains(got, `AND ("users"."name" = 'a' OR "users"."name" = 'b')`) {
		t.Errorf("partial index predicate lost its grouping:\n%s", got)
	}
}
