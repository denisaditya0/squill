package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func TestSelectCloneIndependence(t *testing.T) {
	base := pg.Default.Select(usersID).From(users).Where(usersActive.Eq(true))
	baseSQL := `SELECT "users"."id" FROM "users" WHERE "users"."active" = $1`

	clone := base.Clone().
		Where(usersName.Eq("bob")).
		OrderBy(squill.Asc(usersName)).
		Limit(5)

	check(t, "clone base unchanged", base, baseSQL, []any{true})
	check(t, "clone extended", clone,
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 AND "users"."name" = $2 ORDER BY "users"."name" ASC LIMIT 5`,
		[]any{true, "bob"})

	// Cloning a second time from base stays independent of the first clone.
	clone2 := base.Clone().Offset(10)
	check(t, "clone2 base unchanged", base, baseSQL, []any{true})
	check(t, "clone2 offset", clone2,
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 OFFSET 10`, []any{true})
}

func TestCloneJoinsAndCTE(t *testing.T) {
	base := pg.Default.Select(usersID).From(users).LeftJoin(orders, ordersUserID.EqField(usersID))
	clone := base.Clone().InnerJoin(orders.As("o2"), squill.Raw("1 = 1"))

	check(t, "clone joins base", base,
		`SELECT "users"."id" FROM "users" LEFT JOIN "orders" ON "orders"."user_id" = "users"."id"`, nil)
	check(t, "clone joins extended", clone,
		`SELECT "users"."id" FROM "users" LEFT JOIN "orders" ON "orders"."user_id" = "users"."id" INNER JOIN "orders" AS "o2" ON 1 = 1`, nil)

	cte := pg.Default.With("active_users", pg.Default.Select(usersID).From(users)).Materialized()
	cte2 := cte.Clone().NotMaterialized()

	q1 := pg.Default.Select(squill.Raw("id")).From(cte.Ref()).With(cte)
	q2 := pg.Default.Select(squill.Raw("id")).From(cte2.Ref()).With(cte2)

	check(t, "cte clone original materialized", q1,
		`WITH "active_users" AS MATERIALIZED (SELECT "users"."id" FROM "users") SELECT id FROM "active_users"`, nil)
	check(t, "cte clone copy not materialized", q2,
		`WITH "active_users" AS NOT MATERIALIZED (SELECT "users"."id" FROM "users") SELECT id FROM "active_users"`, nil)
}

func TestInsertUpdateDeleteClone(t *testing.T) {
	baseIns := pg.Default.InsertInto(users).Columns("email", "name").Values("a@x", "A").
		OnConflict("email").DoUpdate("name").
		Where(squill.Existing[bool]("active").Eq(true))
	cloneIns := baseIns.Clone().Values("b@x", "B").Returning(usersID)

	check(t, "insert clone base", baseIns,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "users"."active" = $3`,
		[]any{"a@x", "A", true})
	check(t, "insert clone extended", cloneIns,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2), ($3, $4) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" WHERE "users"."active" = $5 RETURNING "id"`,
		[]any{"a@x", "A", "b@x", "B", true})

	baseUpd := pg.Default.Update(users).Set("name", "bob").Where(usersActive.Eq(true))
	cloneUpd := baseUpd.Clone().Set("email", "b@x").Where(usersID.Eq(int64(1)))
	check(t, "update clone base", baseUpd,
		`UPDATE "users" SET "name" = $1 WHERE "users"."active" = $2`, []any{"bob", true})
	check(t, "update clone extended", cloneUpd,
		`UPDATE "users" SET "name" = $1, "email" = $2 WHERE "users"."active" = $3 AND "users"."id" = $4`,
		[]any{"bob", "b@x", true, int64(1)})

	baseDel := pg.Default.DeleteFrom(users).Where(usersActive.Eq(true))
	cloneDel := baseDel.Clone().Where(usersID.Eq(int64(2)))
	check(t, "delete clone base", baseDel,
		`DELETE FROM "users" WHERE "users"."active" = $1`, []any{true})
	check(t, "delete clone extended", cloneDel,
		`DELETE FROM "users" WHERE "users"."active" = $1 AND "users"."id" = $2`, []any{true, int64(2)})
}

func TestUnionClone(t *testing.T) {
	base := pg.Default.UnionAll(
		pg.Default.Select(usersID).From(users).Where(usersActive.Eq(true)),
		pg.Default.Select(ordersUserID).From(orders),
	)
	clone := base.Clone().OrderBy(squill.Asc(usersID)).Limit(10)

	check(t, "union clone base", base,
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 UNION ALL SELECT "orders"."user_id" FROM "orders"`,
		[]any{true})
	check(t, "union clone extended", clone,
		`SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 UNION ALL SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC LIMIT 10`,
		[]any{true})
}
