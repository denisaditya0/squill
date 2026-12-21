package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestFetchWithTies(t *testing.T) {
	check(t, "with ties pg", pg.Default.
		Select(usersID).From(users).
		OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		`SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC FETCH FIRST 2 ROWS WITH TIES`, nil)

	check(t, "with ties pg offset", pg.Default.
		Select(usersID).From(users).
		OrderBy(squill.Desc(usersID)).Limit(3).Offset(4).WithTies(),
		`SELECT "users"."id" FROM "users" ORDER BY "users"."id" DESC OFFSET 4 ROWS FETCH FIRST 3 ROWS WITH TIES`, nil)

	check(t, "with ties oracle12", oracle.Default.
		Select(usersID).From(users).
		OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		`SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC FETCH FIRST 2 ROWS WITH TIES`, nil)

	// Bound values keep their numbering; WITH TIES adds no placeholders.
	check(t, "with ties keeps placeholders", pg.Default.
		Select(usersID).From(users).
		Where(usersActive.Eq(true)).
		OrderBy(squill.Asc(usersID)).Limit(2).WithTies(),
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 ORDER BY "users"."id" ASC FETCH FIRST 2 ROWS WITH TIES`,
		[]any{true})

	for _, d := range []squill.Dialect{squill.MySQL, squill.SQLite, squill.Oracle11} {
		checkErr(t, "with ties "+d.Name(), squill.New(d).
			Select(usersID).From(users).
			OrderBy(squill.Asc(usersID)).Limit(2).WithTies(), squill.FeatureFetchWithTies)
	}

	expectErrContains(t, "with ties without limit", pg.Default.
		Select(usersID).From(users).OrderBy(squill.Asc(usersID)).WithTies(),
		"WithTies() requires Limit()")
	expectErrContains(t, "with ties without order", pg.Default.
		Select(usersID).From(users).Limit(2).WithTies(),
		"WithTies() requires OrderBy()")
	expectErrContains(t, "with ties plus lock", pg.Default.
		Select(usersID).From(users).OrderBy(squill.Asc(usersID)).Limit(2).WithTies().ForUpdate(),
		"WithTies() cannot be combined with row locking")
}

func TestRowLockingExtras(t *testing.T) {
	check(t, "for update of table pg", pg.Default.Select(usersID).From(users).ForUpdateOf(users),
		`SELECT "users"."id" FROM "users" FOR UPDATE OF "users"`, nil)

	// A Field resolves to its table on PostgreSQL/MySQL and to its column on
	// Oracle: the target form is dialect data, the call site is identical.
	check(t, "for update of field pg", pg.Default.Select(usersID).From(users).ForUpdateOf(usersID),
		`SELECT "users"."id" FROM "users" FOR UPDATE OF "users"`, nil)

	u := users.As("u")
	uID := squill.NewField[int64](u, "id")
	check(t, "for update of alias pg", pg.Default.Select(uID).From(u).ForUpdateOf(u),
		`SELECT "u"."id" FROM "users" AS "u" FOR UPDATE OF "u"`, nil)

	check(t, "for update of schema table pg", pg.Default.
		Select(usersID).From(squill.TIn("app", "users")).ForUpdateOf(squill.TIn("app", "users")),
		`SELECT "users"."id" FROM "app"."users" FOR UPDATE OF "users"`, nil)

	check(t, "for no key update of pg", pg.Default.Select(usersID).From(users).ForNoKeyUpdate().ForUpdateOf(users),
		`SELECT "users"."id" FROM "users" FOR NO KEY UPDATE OF "users"`, nil)

	check(t, "for key share pg", pg.Default.Select(usersID).From(users).ForKeyShare(),
		`SELECT "users"."id" FROM "users" FOR KEY SHARE`, nil)

	check(t, "for share of nowait mysql", mysql.Default.Select(usersID).From(users).ForUpdateOf(users).ForShare().NoWait(),
		"SELECT `users`.`id` FROM `users` FOR SHARE OF `users` NOWAIT", nil)

	check(t, "for update of column oracle12", oracle.Default.Select(usersID).From(users).ForUpdateOf(usersID),
		`SELECT "users"."id" FROM "users" FOR UPDATE OF "users"."id"`, nil)

	check(t, "wait oracle12", oracle.Default.Select(usersID).From(users).ForUpdate().Wait(5),
		`SELECT "users"."id" FROM "users" FOR UPDATE WAIT 5`, nil)

	check(t, "for update of wait oracle11", oracle.V11.Select(usersID).From(users).ForUpdateOf(usersID).Wait(2),
		`SELECT "users"."id" FROM "users" FOR UPDATE OF "users"."id" WAIT 2`, nil)

	checkErr(t, "for update of sqlite", sqlite.Default.Select(usersID).From(users).ForUpdateOf(users), squill.FeatureLockOf)
	checkErr(t, "for no key update mysql", mysql.Default.Select(usersID).From(users).ForNoKeyUpdate(), squill.FeatureForNoKeyUpdate)
	checkErr(t, "for no key update sqlite", sqlite.Default.Select(usersID).From(users).ForNoKeyUpdate(), squill.FeatureForNoKeyUpdate)
	checkErr(t, "for key share oracle12", oracle.Default.Select(usersID).From(users).ForKeyShare(), squill.FeatureForKeyShare)
	checkErr(t, "wait pg", pg.Default.Select(usersID).From(users).ForUpdate().Wait(5), squill.FeatureLockWait)
	checkErr(t, "wait mysql", mysql.Default.Select(usersID).From(users).ForUpdate().Wait(5), squill.FeatureLockWait)

	expectErrContains(t, "wait without lock", oracle.Default.Select(usersID).From(users).Wait(5),
		"require ForUpdate() or ForShare()")
	expectErrContains(t, "for update of table on oracle", oracle.Default.Select(usersID).From(users).ForUpdateOf(users),
		"takes columns")
}
