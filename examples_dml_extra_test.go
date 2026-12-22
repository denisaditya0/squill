package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

func Example_queriesDMLInsertVariants() {
	users := squill.T("users")
	usersName := squill.NewField[string](users, "name")

	fmt.Println("insertFromSelect:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email", "name").
			FromSelect(db.Select(usersName, usersName).From(users))
	})
	fmt.Println("defaultValues:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).DefaultValues()
	})
	fmt.Println("doNothing:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email").Values("a@x").
			OnConflict("email").DoNothing()
	})
	fmt.Println("onConstraint:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email").Values("a@x").
			OnConflict().OnConstraint("users_email_key").DoUpdate("email")
	})
	// Output:
	// insertFromSelect:
	// postgresql: INSERT INTO "users" ("email", "name") SELECT "users"."name", "users"."name" FROM "users"
	// mysql: INSERT INTO `users` (`email`, `name`) SELECT `users`.`name`, `users`.`name` FROM `users`
	// sqlite: INSERT INTO "users" ("email", "name") SELECT "users"."name", "users"."name" FROM "users"
	// oracle (12c+): INSERT INTO "users" ("email", "name") SELECT "users"."name", "users"."name" FROM "users"
	// oracle (11g): INSERT INTO "users" ("email", "name") SELECT "users"."name", "users"."name" FROM "users"
	// defaultValues:
	// postgresql: INSERT INTO "users" DEFAULT VALUES
	// mysql: INSERT INTO `users` () VALUES ()
	// sqlite: INSERT INTO "users" DEFAULT VALUES
	// oracle (12c+): error: squill: INSERT DEFAULT VALUES is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: INSERT DEFAULT VALUES is not supported by dialect oracle (11g)
	// doNothing:
	// postgresql: INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT ("email") DO NOTHING | args=[a@x]
	// mysql: error: squill: upsert DO NOTHING is not supported by dialect mysql
	// sqlite: INSERT INTO "users" ("email") VALUES (?) ON CONFLICT ("email") DO NOTHING | args=[a@x]
	// oracle (12c+): error: squill: upsert DO NOTHING is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: upsert DO NOTHING is not supported by dialect oracle (11g)
	// onConstraint:
	// postgresql: INSERT INTO "users" ("email") VALUES ($1) ON CONFLICT ON CONSTRAINT "users_email_key" DO UPDATE SET "email" = EXCLUDED."email" | args=[a@x]
	// mysql: error: squill: upsert ON CONSTRAINT target is not supported by dialect mysql
	// sqlite: error: squill: upsert ON CONSTRAINT target is not supported by dialect sqlite
	// oracle (12c+): error: squill: upsert ON CONSTRAINT target is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: upsert ON CONSTRAINT target is not supported by dialect oracle (11g)
}

func Example_queriesDMLUpdateDelete() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	fmt.Println("updateFrom:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.Update(users).Set("name", "x").From(orders).
			Where(ordersUserID.EqField(usersID))
	})
	fmt.Println("deleteUsing:")
	printDialects(func(db *squill.DB) squill.Statement {
		return db.DeleteFrom(users).Using(orders).
			Where(ordersUserID.EqField(usersID))
	})
	// Output:
	// updateFrom:
	// postgresql: UPDATE "users" SET "name" = $1 FROM "orders" WHERE "orders"."user_id" = "users"."id" | args=[x]
	// mysql: error: squill: UPDATE ... FROM is not supported by dialect mysql
	// sqlite: UPDATE "users" SET "name" = ? FROM "orders" WHERE "orders"."user_id" = "users"."id" | args=[x]
	// oracle (12c+): error: squill: UPDATE ... FROM is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: UPDATE ... FROM is not supported by dialect oracle (11g)
	// deleteUsing:
	// postgresql: DELETE FROM "users" USING "orders" WHERE "orders"."user_id" = "users"."id"
	// mysql: error: squill: DELETE ... USING is not supported by dialect mysql
	// sqlite: error: squill: DELETE ... USING is not supported by dialect sqlite
	// oracle (12c+): error: squill: DELETE ... USING is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: DELETE ... USING is not supported by dialect oracle (11g)
}
