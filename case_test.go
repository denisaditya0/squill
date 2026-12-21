package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

func TestSearchedCase(t *testing.T) {
	label := squill.NewCase[string](nil).
		When(usersActive.Eq(true), "active").
		When(usersActive.Eq(false), "inactive").
		Else("unknown")

	// The CASE is a Value[string]: predicates can be called on it directly.
	check(t, "searched case", pg.Default.
		Select(usersID, squill.As(label, "state")).
		From(users).
		Where(label.Ne("blocked")),
		`SELECT "users"."id", CASE WHEN "users"."active" = $1 THEN $2 WHEN "users"."active" = $3 THEN $4 ELSE $5 END AS "state" FROM "users" WHERE CASE WHEN "users"."active" = $6 THEN $7 WHEN "users"."active" = $8 THEN $9 ELSE $10 END <> $11`,
		[]any{true, "active", false, "inactive", "unknown", true, "active", false, "inactive", "unknown", "blocked"})
}

func TestSimpleCase(t *testing.T) {
	simple := squill.NewCase[string](usersActive).
		When(true, "on").
		When(false, "off").
		Else("other")

	check(t, "simple case mysql", mysql.Default.
		Select(squill.As(simple, "flag")).From(users),
		"SELECT CASE `users`.`active` WHEN ? THEN ? WHEN ? THEN ? ELSE ? END AS `flag` FROM `users`",
		[]any{true, "on", false, "off", "other"})
}

func TestCaseInAggregate(t *testing.T) {
	score := squill.NewCase[int64](nil).
		When(usersActive.Eq(true), int64(1)).
		Else(int64(0))

	// Use score.Value when a helper expects Value[T] (aggregates, arithmetic).
	check(t, "sum of case", pg.Default.
		Select(squill.Sum(score.Value)).From(users),
		`SELECT SUM(CASE WHEN "users"."active" = $1 THEN $2 ELSE $3 END) FROM "users"`,
		[]any{true, int64(1), int64(0)})

	check(t, "case predicate", pg.Default.
		Select(squill.CountStar()).From(users).Having(score.Gt(int64(0))),
		`SELECT COUNT(*) FROM "users" HAVING CASE WHEN "users"."active" = $1 THEN $2 ELSE $3 END > $4`,
		[]any{true, int64(1), int64(0), int64(0)})
}

func TestCaseValidation(t *testing.T) {
	_, _, err := pg.Default.Select(squill.NewCase[int64](nil)).ToSQL()
	if err == nil {
		t.Fatal("expected error for CASE without When branches")
	}
}
