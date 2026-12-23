package squill_test

import (
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestOptionalEqBindReuse(t *testing.T) {
	// Numbered-placeholder dialects bind the value once and reuse the marker.
	check(t, "optional eq pg",
		pg.Default.Select(usersID).From(users).Where(squill.OptionalEq(usersName, "bob")),
		`SELECT "users"."id" FROM "users" WHERE ($1 = '' OR "users"."name" = $1)`, []any{"bob"})
	check(t, "optional eq oracle",
		oracle.Default.Select(usersID).From(users).Where(squill.OptionalEq(usersName, "bob")),
		`SELECT "users"."id" FROM "users" WHERE (:1 = '' OR "users"."name" = :1)`, []any{"bob"})

	// Positional styles bind twice so the SQL stays correct.
	check(t, "optional eq mysql",
		mysql.Default.Select(usersID).From(users).Where(squill.OptionalEq(usersName, "bob")),
		"SELECT `users`.`id` FROM `users` WHERE (? = '' OR `users`.`name` = ?)", []any{"bob", "bob"})
	check(t, "optional eq sqlite",
		sqlite.Default.Select(usersID).From(users).Where(squill.OptionalEq(usersName, "bob")),
		`SELECT "users"."id" FROM "users" WHERE (? = '' OR "users"."name" = ?)`, []any{"bob", "bob"})
}

func TestOptionalILikePrefix(t *testing.T) {
	check(t, "optional ilike pg",
		pg.Default.Select(usersID).From(users).Where(squill.OptionalILikePrefix(usersName, "ali")),
		`SELECT "users"."id" FROM "users" WHERE ($1 = '' OR "users"."name" ILIKE $2 ESCAPE E'\\')`,
		[]any{"ali", "ali%"})
	check(t, "optional ilike mysql",
		mysql.Default.Select(usersID).From(users).Where(squill.OptionalILikePrefix(usersName, "ali")),
		"SELECT `users`.`id` FROM `users` WHERE (? = '' OR LOWER(`users`.`name`) LIKE LOWER(?) ESCAPE '\\\\')",
		[]any{"ali", "ali%"})
	check(t, "optional ilike sqlite",
		sqlite.Default.Select(usersID).From(users).Where(squill.OptionalILikePrefix(usersName, "ali")),
		`SELECT "users"."id" FROM "users" WHERE (? = '' OR LOWER("users"."name") LIKE LOWER(?) ESCAPE '\')`,
		[]any{"ali", "ali%"})
	check(t, "optional ilike oracle",
		oracle.Default.Select(usersID).From(users).Where(squill.OptionalILikePrefix(usersName, "ali")),
		`SELECT "users"."id" FROM "users" WHERE (:1 = '' OR LOWER("users"."name") LIKE LOWER(:2) ESCAPE '\')`,
		[]any{"ali", "ali%"})

	// The prefix is literal: % and _ from the caller are escaped, not wildcards.
	sql, args, err := pg.Default.Select(usersID).From(users).
		Where(squill.OptionalILikePrefix(usersName, "100%_")).ToSQL()
	if err != nil {
		t.Fatalf("wildcard prefix: %v", err)
	}
	if !strings.Contains(sql, "ILIKE $2 ESCAPE") {
		t.Errorf("prefix pattern must carry an ESCAPE clause: %s", sql)
	}
	if len(args) != 2 || args[1] != `100\%\_%` {
		t.Errorf("args = %#v, want escaped pattern 100\\%%\\_%%", args)
	}
}

func TestOptionalFiltersEmptyShortCircuit(t *testing.T) {
	dbs := []struct {
		name string
		db   *squill.DB
	}{
		{"pg", pg.Default},
		{"mysql", mysql.Default},
		{"sqlite", sqlite.Default},
		{"oracle", oracle.Default},
	}
	for _, d := range dbs {
		for name, expr := range map[string]squill.Expr{
			"optional eq":     squill.OptionalEq(usersName, ""),
			"optional prefix": squill.OptionalILikePrefix(usersName, ""),
		} {
			sql, args, err := d.db.Select(usersID).From(users).Where(expr).ToSQL()
			if err != nil {
				t.Fatalf("%s/%s: %v", d.name, name, err)
			}
			if !strings.HasSuffix(sql, "WHERE 1 = 1") || len(args) != 0 {
				t.Errorf("%s/%s = %q args %#v, want WHERE 1 = 1 with no binds", d.name, name, sql, args)
			}
		}
	}
}
