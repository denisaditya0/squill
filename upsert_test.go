package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestUpsertAcrossDialects(t *testing.T) {
	build := func(d squill.Dialect) query {
		return squill.New(d).
			InsertInto(users).
			Columns("email", "name").
			Values("a@x", "A").
			OnConflict("email").
			DoUpdate("name")
	}

	check(t, "upsert pg", build(squill.Postgres),
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`,
		[]any{"a@x", "A"})

	check(t, "upsert sqlite", build(squill.SQLite),
		`INSERT INTO "users" ("email", "name") VALUES (?, ?) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name"`,
		[]any{"a@x", "A"})

	check(t, "upsert mysql", build(squill.MySQL),
		"INSERT INTO `users` (`email`, `name`) VALUES (?, ?) AS new_row ON DUPLICATE KEY UPDATE `name` = new_row.`name`",
		[]any{"a@x", "A"})

	oracleSQL := `MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "name" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "name" = sqlb_s."name" WHEN NOT MATCHED THEN INSERT ("email", "name") VALUES (sqlb_s."email", sqlb_s."name")`
	check(t, "upsert oracle12", build(squill.Oracle12), oracleSQL, []any{"a@x", "A"})
	check(t, "upsert oracle11", build(squill.Oracle11), oracleSQL, []any{"a@x", "A"})
}

func TestUpsertMultiRowReturning(t *testing.T) {
	q := pg.Default.InsertInto(users).
		Columns("email", "name").
		Values("a@x", "A").
		Values("b@x", "B").
		OnConflict("email").
		DoUpdate("name").
		Returning(usersID)

	check(t, "upsert multi row returning", q,
		`INSERT INTO "users" ("email", "name") VALUES ($1, $2), ($3, $4) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" RETURNING "id"`,
		[]any{"a@x", "A", "b@x", "B"})

	// SQLite RETURNING works too.
	q2 := sqlite.Default.InsertInto(users).
		Columns("email", "name").
		Values("a@x", "A").
		OnConflict("email").
		DoUpdate("name").
		Returning(usersID)
	check(t, "upsert sqlite returning", q2,
		`INSERT INTO "users" ("email", "name") VALUES (?, ?) ON CONFLICT ("email") DO UPDATE SET "name" = EXCLUDED."name" RETURNING "id"`,
		[]any{"a@x", "A"})
}

func TestUpsertDoUpdateSetWithBinds(t *testing.T) {
	build := func(d squill.Dialect) query {
		return squill.New(d).
			InsertInto(orders).
			Columns("id", "total", "visits").
			Values(int64(1), int64(100), int64(0)).
			OnConflict("id").
			DoUpdateSet(
				squill.Assign("total", squill.Excluded[int64]("total")),
				squill.Assign("visits", squill.Add(squill.Excluded[int64]("visits"), squill.Val(int64(1)))),
				squill.Assign("updated_at", squill.Raw("CURRENT_TIMESTAMP")),
			)
	}

	check(t, "upsert set pg", build(squill.Postgres),
		`INSERT INTO "orders" ("id", "total", "visits") VALUES ($1, $2, $3) ON CONFLICT ("id") DO UPDATE SET "total" = EXCLUDED."total", "visits" = (EXCLUDED."visits" + $4), "updated_at" = CURRENT_TIMESTAMP`,
		[]any{int64(1), int64(100), int64(0), int64(1)})

	check(t, "upsert set mysql", build(squill.MySQL),
		"INSERT INTO `orders` (`id`, `total`, `visits`) VALUES (?, ?, ?) AS new_row ON DUPLICATE KEY UPDATE `total` = new_row.`total`, `visits` = (new_row.`visits` + ?), `updated_at` = CURRENT_TIMESTAMP",
		[]any{int64(1), int64(100), int64(0), int64(1)})

	check(t, "upsert set oracle", build(squill.Oracle12),
		`MERGE INTO "orders" sqlb_t USING (SELECT :1 AS "id", :2 AS "total", :3 AS "visits" FROM dual) sqlb_s ON (sqlb_t."id" = sqlb_s."id") WHEN MATCHED THEN UPDATE SET "total" = sqlb_s."total", "visits" = (sqlb_s."visits" + :4), "updated_at" = CURRENT_TIMESTAMP WHEN NOT MATCHED THEN INSERT ("id", "total", "visits") VALUES (sqlb_s."id", sqlb_s."total", sqlb_s."visits")`,
		[]any{int64(1), int64(100), int64(0), int64(1)})
}

func TestUpsertMultiRowOracleMerge(t *testing.T) {
	q := oracle.Default.InsertInto(users).
		Columns("email", "name").
		Values("a@x", "A").
		Values("b@x", "B").
		OnConflict("email").
		DoUpdate("name")

	check(t, "upsert merge multi row", q,
		`MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "name" FROM dual UNION ALL SELECT :3, :4 FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "name" = sqlb_s."name" WHEN NOT MATCHED THEN INSERT ("email", "name") VALUES (sqlb_s."email", sqlb_s."name")`,
		[]any{"a@x", "A", "b@x", "B"})
}

func TestUpsertDoNothing(t *testing.T) {
	// PG with target.
	check(t, "do nothing pg target", pg.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict("email").DoNothing(),
		`INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT ("email") DO NOTHING`,
		[]any{"a@x"})

	// PG without target: ON CONFLICT DO NOTHING.
	check(t, "do nothing pg no target", pg.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict().DoNothing(),
		`INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT DO NOTHING`,
		[]any{"a@x"})

	check(t, "do nothing sqlite", sqlite.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict("email").DoNothing(),
		`INSERT INTO "users" ("email") VALUES (?) ON CONFLICT ("email") DO NOTHING`,
		[]any{"a@x"})

	checkErr(t, "do nothing mysql unsupported", mysql.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict("email").DoNothing(), squill.FeatureUpsertDoNothing)

	checkErr(t, "do nothing oracle unsupported", oracle.Default.
		InsertInto(users).Columns("email").Values("a@x").
		OnConflict("email").DoNothing(), squill.FeatureUpsertDoNothing)
}

func TestUpsertErrors(t *testing.T) {
	expectErrContains(t, "pg do update without target", pg.Default.
		InsertInto(users).Columns("email", "name").Values("a", "A").
		OnConflict().DoUpdate("name"),
		"requires conflict target columns")

	expectErrContains(t, "empty do update", pg.Default.
		InsertInto(users).Columns("email").Values("a").
		OnConflict("email").DoUpdate(),
		"requires at least one column or assignment")

	expectErrContains(t, "oracle upsert requires columns", oracle.Default.
		InsertInto(users).Values("a", "A").
		OnConflict("email").DoUpdate("name"),
		"requires Columns")

	expectErrContains(t, "oracle target must be in columns", oracle.Default.
		InsertInto(users).Columns("name").Values("A").
		OnConflict("email").DoUpdate("name"),
		`target column "email" must be listed in Columns`)

	expectErrContains(t, "oracle cannot update conflict column", oracle.Default.
		InsertInto(users).Columns("email", "name").Values("a@x", "A").
		OnConflict("email").DoUpdate("email", "name"),
		`cannot update conflict target column "email"`)

	checkErr(t, "oracle upsert returning unsupported", oracle.Default.
		InsertInto(users).Columns("email", "name").Values("a@x", "A").
		OnConflict("email").DoUpdate("name").Returning(usersID), squill.FeatureReturning)

	expectErrContains(t, "row/column mismatch", pg.Default.
		InsertInto(users).Columns("email", "name").Values("only-one"),
		"has 1 values but 2 columns")
}

func TestMultiRowInsertOracleEmulation(t *testing.T) {
	q := oracle.V11.InsertInto(users).Columns("name", "email").
		Values("a", "a@x").Values("b", "b@x")

	check(t, "oracle multi row insert all", q,
		`INSERT ALL INTO "users" ("name", "email") VALUES (:1, :2) INTO "users" ("name", "email") VALUES (:3, :4) SELECT 1 FROM DUAL`,
		[]any{"a", "a@x", "b", "b@x"})

	// Single row stays a normal INSERT on Oracle.
	check(t, "oracle single row insert", oracle.V11.InsertInto(users).Columns("name").Values("a"),
		`INSERT INTO "users" ("name") VALUES (:1)`, []any{"a"})

	// Native multi-row insert for PG/MySQL/SQLite still renders VALUES (...), (...).
	check(t, "pg multi row insert", pg.Default.InsertInto(users).Columns("name").Values("a").Values("b"),
		`INSERT INTO "users" ("name") VALUES ($1), ($2)`, []any{"a", "b"})
}
