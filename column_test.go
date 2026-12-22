package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

// TestUnqualifiedColumn covers C(name): the column form needed for a
// set-returning function's output, which belongs to no table and must not be
// qualified.
func TestUnqualifiedColumn(t *testing.T) {
	srf := func() squill.Expr {
		return squill.As(squill.Func[string]("jsonb_array_elements_text", usersName), "scenario_name")
	}

	cases := []struct {
		name string
		stmt squill.Statement
		want string
	}{
		{
			name: "srf output column",
			stmt: pg.Default.Select(squill.C("scenario_name")).From(srf()),
			want: `SELECT "scenario_name" FROM jsonb_array_elements_text("users"."name") AS "scenario_name"`,
		},
		{
			name: "unqualified column with mysql quoting",
			stmt: mysql.Default.Select(squill.C("scenario_name")).From(srf()),
			want: "SELECT `scenario_name` FROM jsonb_array_elements_text(`users`.`name`) AS `scenario_name`",
		},
		{
			name: "unqualified column in a predicate",
			stmt: pg.Default.Select(squill.C("id")).From(squill.T("users")).Where(squill.Op(squill.C("id"), ">", 0)),
			want: `SELECT "id" FROM "users" WHERE ("id" > $1)`,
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
