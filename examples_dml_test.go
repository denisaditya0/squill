package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesDMLInsertModifiers() {
	users := squill.T("users")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email").Values("a@x").Ignore()
	})
	// Output:
	// postgresql: error: squill: INSERT IGNORE is not supported by dialect postgresql
	// mysql: INSERT IGNORE INTO `users` (`email`) VALUES (?) | args=[a@x]
	// sqlite: INSERT OR IGNORE INTO "users" ("email") VALUES (?) | args=[a@x]
	// oracle (12c+): error: squill: INSERT IGNORE is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: INSERT IGNORE is not supported by dialect oracle (11g)
}

func Example_queriesDMLUpsertTargetWhere() {
	users := squill.T("users")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email", "active").Values("a@x", true).
			OnConflict("email").
			TargetWhere(squill.Existing[bool]("active").Eq(true)).
			DoUpdate("active")
	})
	// Output:
	// postgresql: INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") WHERE "users"."active" = $3 DO UPDATE SET "active" = EXCLUDED."active" | args=[a@x true true]
	// mysql: error: squill: ON CONFLICT ... WHERE (partial index predicate) is not supported by dialect mysql
	// sqlite: INSERT INTO "users" ("email", "active") VALUES (?, ?) ON CONFLICT ("email") WHERE "users"."active" = ? DO UPDATE SET "active" = EXCLUDED."active" | args=[a@x true true]
	// oracle (12c+): error: squill: ON CONFLICT ... WHERE (partial index predicate) is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: ON CONFLICT ... WHERE (partial index predicate) is not supported by dialect oracle (11g)
}

func Example_queriesDMLUpdateReturning() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersName := squill.NewField[string](users, "name")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Update(users).Set("name", "bob").Where(usersID.Eq(int64(7))).
			Returning(usersID, usersName)
	})
	// Output:
	// postgresql: UPDATE "users" SET "name" = $1 WHERE "users"."id" = $2 RETURNING "id", "name" | args=[bob 7]
	// mysql: error: squill: RETURNING is not supported by dialect mysql
	// sqlite: UPDATE "users" SET "name" = ? WHERE "users"."id" = ? RETURNING "id", "name" | args=[bob 7]
	// oracle (12c+): error: squill: RETURNING is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: RETURNING is not supported by dialect oracle (11g)
}
