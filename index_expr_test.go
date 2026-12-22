package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

// TestIndexSubscript covers squill.Index, the array-element access needed by
// ports that write `(array_agg(x ORDER BY y))[1]` by hand.
func TestIndexSubscript(t *testing.T) {
	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "aggregate subscript",
			stmt: func() squill.Statement {
				return pg.Default.Select(
					squill.Index(squill.ArrayAgg(usersName).OrderBy(usersID), 1),
				).From(users)
			}(),
			want: `SELECT (ARRAY_AGG("users"."name" ORDER BY "users"."id"))[1] FROM "users"`,
		},
		{
			name: "column subscript",
			stmt: func() squill.Statement {
				return pg.Default.Select(squill.Index(usersID, 2)).From(users)
			}(),
			want: `SELECT ("users"."id")[2] FROM "users"`,
		},
		{
			name: "subscript in a comparison",
			stmt: func() squill.Statement {
				return pg.Default.Select(usersID).From(users).
					Where(squill.Index(usersID, 1).Eq(int64(5)))
			}(),
			want: `SELECT "users"."id" FROM "users" WHERE ("users"."id")[1] = $1`,
		},
		{
			name: "raw target keeps its own grouping",
			stmt: func() squill.Statement {
				return mysql.Default.Select(
					squill.Index(squill.Raw("array_agg(`users`.`name`)"), 1),
				).From(users)
			}(),
			want: "SELECT (array_agg(`users`.`name`))[1] FROM `users`",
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

// TestIndexRejectsNonPositive pins fail-closed: SQL arrays are 1-based, so a
// zero or negative subscript is a bug in the caller, not something to render.
func TestIndexRejectsNonPositive(t *testing.T) {
	for _, n := range []int{0, -1} {
		stmt := pg.Default.Select(squill.Index(usersID, n)).From(users)
		if _, _, err := stmt.ToSQL(); err == nil {
			t.Errorf("Index(_, %d) rendered; want an error", n)
		}
	}
}
