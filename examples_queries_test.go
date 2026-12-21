package squill_test

import (
	"fmt"

	"github.com/denisaditya0/squill"
)

// printDialects renders one query for every built-in dialect, so examples show
// dialect differences side by side. It also renders *UnsupportedError results
// as text, which is part of the contract.
func printDialects(build func(*squill.DB) squill.Statement) {
	for _, d := range squill.BuiltinDialects() {
		sql, args, err := build(squill.New(d)).ToSQL()
		if err != nil {
			fmt.Printf("%s: error: %v\n", d.Name(), err)
			continue
		}
		if len(args) > 0 {
			fmt.Printf("%s: %s | args=%v\n", d.Name(), sql, args)
		} else {
			fmt.Printf("%s: %s\n", d.Name(), sql)
		}
	}
}

func Example_queriesMultiAggregate() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")
	ordersTotal := squill.NewField[float64](orders, "total")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersActive, squill.CountStar(), squill.Sum(ordersTotal)).
			From(users).
			InnerJoin(orders, ordersUserID.EqField(usersID)).
			GroupBy(usersActive).
			Having(squill.CountStar().Gt(int64(1))).
			OrderBy(squill.Desc(squill.CountStar()), squill.Asc(squill.Sum(ordersTotal))).
			Limit(5)
	})
	// Output:
	// postgresql: SELECT "users"."active", COUNT(*), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" HAVING COUNT(*) > $1 ORDER BY COUNT(*) DESC, SUM("orders"."total") ASC LIMIT 5 | args=[1]
	// mysql: SELECT `users`.`active`, COUNT(*), SUM(`orders`.`total`) FROM `users` INNER JOIN `orders` ON `orders`.`user_id` = `users`.`id` GROUP BY `users`.`active` HAVING COUNT(*) > ? ORDER BY COUNT(*) DESC, SUM(`orders`.`total`) ASC LIMIT 5 | args=[1]
	// sqlite: SELECT "users"."active", COUNT(*), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" HAVING COUNT(*) > ? ORDER BY COUNT(*) DESC, SUM("orders"."total") ASC LIMIT 5 | args=[1]
	// oracle (12c+): SELECT "users"."active", COUNT(*), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" HAVING COUNT(*) > :1 ORDER BY COUNT(*) DESC, SUM("orders"."total") ASC FETCH FIRST 5 ROWS ONLY | args=[1]
	// oracle (11g): SELECT * FROM (SELECT "users"."active", COUNT(*), SUM("orders"."total") FROM "users" INNER JOIN "orders" ON "orders"."user_id" = "users"."id" GROUP BY "users"."active" HAVING COUNT(*) > :1 ORDER BY COUNT(*) DESC, SUM("orders"."total") ASC) sqlb_w WHERE ROWNUM <= 5 | args=[1]
}

func Example_queriesCTE() {
	printDialects(func(db *squill.DB) squill.Statement {
		nums := squill.T("nums")
		q := db.UnionAll(
			db.Select(squill.Raw("1 AS n")),
			db.Select(squill.Raw("n + 1")).From(nums).Where(squill.Raw("n < 3")),
		)
		cte := db.WithRecursive("nums", q)
		return db.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
	})
	// Output:
	// postgresql: WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SELECT n FROM "nums"
	// mysql: WITH RECURSIVE `nums` AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM `nums` WHERE n < 3) SELECT n FROM `nums`
	// sqlite: WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SELECT n FROM "nums"
	// oracle (12c+): WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SELECT n FROM "nums"
	// oracle (11g): WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SELECT n FROM "nums"
}

func Example_queriesSetOps() {
	users := squill.T("users")
	orders := squill.T("orders")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.UnionAll(
			db.Select(usersID).From(users).Where(usersActive.Eq(true)),
			db.Select(ordersUserID).From(orders),
		).OrderBy(squill.Asc(usersID)).Limit(10)
	})
	// Output:
	// postgresql: SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 UNION ALL SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC LIMIT 10 | args=[true]
	// mysql: SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? UNION ALL SELECT `orders`.`user_id` FROM `orders` ORDER BY `users`.`id` ASC LIMIT 10 | args=[true]
	// sqlite: SELECT "users"."id" FROM "users" WHERE "users"."active" = ? UNION ALL SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC LIMIT 10 | args=[true]
	// oracle (12c+): SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 UNION ALL SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC FETCH FIRST 10 ROWS ONLY | args=[true]
	// oracle (11g): SELECT * FROM (SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 UNION ALL SELECT "orders"."user_id" FROM "orders" ORDER BY "users"."id" ASC) sqlb_w WHERE ROWNUM <= 10 | args=[true]
}

func Example_queriesWindowFrame() {
	orders := squill.T("orders")
	ordersID := squill.NewField[int64](orders, "id")
	ordersTotal := squill.NewField[float64](orders, "total")
	ordersUserID := squill.NewField[int64](orders, "user_id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(
			ordersUserID,
			squill.As(squill.Sum(ordersTotal).Over(
				squill.PartitionBy(ordersUserID),
				squill.OrderBy(squill.Asc(ordersID)),
				squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
			), "running"),
		).From(orders)
	})
	// Output:
	// postgresql: SELECT "orders"."user_id", SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS "running" FROM "orders"
	// mysql: SELECT `orders`.`user_id`, SUM(`orders`.`total`) OVER (PARTITION BY `orders`.`user_id` ORDER BY `orders`.`id` ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS `running` FROM `orders`
	// sqlite: SELECT "orders"."user_id", SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS "running" FROM "orders"
	// oracle (12c+): SELECT "orders"."user_id", SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS "running" FROM "orders"
	// oracle (11g): SELECT "orders"."user_id", SUM("orders"."total") OVER (PARTITION BY "orders"."user_id" ORDER BY "orders"."id" ASC ROWS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW) AS "running" FROM "orders"
}

func Example_queriesPagination() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersID).From(users).OrderBy(squill.Asc(usersID)).Limit(10).Offset(5)
	})
	// Output:
	// postgresql: SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC LIMIT 10 OFFSET 5
	// mysql: SELECT `users`.`id` FROM `users` ORDER BY `users`.`id` ASC LIMIT 10 OFFSET 5
	// sqlite: SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC LIMIT 10 OFFSET 5
	// oracle (12c+): SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC OFFSET 5 ROWS FETCH NEXT 10 ROWS ONLY
	// oracle (11g): SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (SELECT "users"."id" FROM "users" ORDER BY "users"."id" ASC) sqlb_w WHERE ROWNUM <= 15) WHERE sqlb_rn > 5
}

func Example_queriesLocking() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(usersID).From(users).Where(usersActive.Eq(true)).ForUpdate().SkipLocked()
	})
	// Output:
	// postgresql: SELECT "users"."id" FROM "users" WHERE "users"."active" = $1 FOR UPDATE SKIP LOCKED | args=[true]
	// mysql: SELECT `users`.`id` FROM `users` WHERE `users`.`active` = ? FOR UPDATE SKIP LOCKED | args=[true]
	// sqlite: error: squill: SELECT ... FOR UPDATE is not supported by dialect sqlite
	// oracle (12c+): SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 FOR UPDATE SKIP LOCKED | args=[true]
	// oracle (11g): SELECT "users"."id" FROM "users" WHERE "users"."active" = :1 FOR UPDATE SKIP LOCKED | args=[true]
}

func Example_queriesUpsert() {
	users := squill.T("users")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.InsertInto(users).Columns("email", "active").Values("a@x", true).
			OnConflict("email").DoUpdate("active")
	})
	// Output:
	// postgresql: INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") DO UPDATE SET "active" = EXCLUDED."active" | args=[a@x true]
	// mysql: INSERT INTO `users` (`email`, `active`) VALUES (?, ?) AS new_row ON DUPLICATE KEY UPDATE `active` = new_row.`active` | args=[a@x true]
	// sqlite: INSERT INTO "users" ("email", "active") VALUES (?, ?) ON CONFLICT ("email") DO UPDATE SET "active" = EXCLUDED."active" | args=[a@x true]
	// oracle (12c+): MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "active" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "active" = sqlb_s."active" WHEN NOT MATCHED THEN INSERT ("email", "active") VALUES (sqlb_s."email", sqlb_s."active") | args=[a@x true]
	// oracle (11g): MERGE INTO "users" sqlb_t USING (SELECT :1 AS "email", :2 AS "active" FROM dual) sqlb_s ON (sqlb_t."email" = sqlb_s."email") WHEN MATCHED THEN UPDATE SET "active" = sqlb_s."active" WHEN NOT MATCHED THEN INSERT ("email", "active") VALUES (sqlb_s."email", sqlb_s."active") | args=[a@x true]
}

func Example_queriesDDL() {
	printDialects(func(db *squill.DB) squill.Statement {
		return db.CreateTable("users").
			Column("id", squill.BigInt).PrimaryKey().
			Column("email", squill.VarChar(255)).NotNull().Unique().
			Column("active", squill.Bool).NotNull()
	})
	// Output:
	// postgresql: CREATE TABLE "users" ("id" BIGINT PRIMARY KEY, "email" VARCHAR(255) NOT NULL UNIQUE, "active" BOOLEAN NOT NULL)
	// mysql: CREATE TABLE `users` (`id` BIGINT PRIMARY KEY, `email` VARCHAR(255) NOT NULL UNIQUE, `active` BOOLEAN NOT NULL)
	// sqlite: CREATE TABLE "users" ("id" INTEGER PRIMARY KEY, "email" TEXT NOT NULL UNIQUE, "active" INTEGER NOT NULL)
	// oracle (12c+): CREATE TABLE "users" ("id" NUMBER(19) PRIMARY KEY, "email" VARCHAR2(255) NOT NULL UNIQUE, "active" NUMBER(1) NOT NULL)
	// oracle (11g): CREATE TABLE "users" ("id" NUMBER(19) PRIMARY KEY, "email" VARCHAR2(255) NOT NULL UNIQUE, "active" NUMBER(1) NOT NULL)
}

func Example_queriesExpressions() {
	users := squill.T("users")
	usersName := squill.NewField[string](users, "name")

	printDialects(func(db *squill.DB) squill.Statement {
		return db.Select(
			squill.Extract(squill.ExtractYear, squill.Raw("CURRENT_DATE")),
			squill.Collate(usersName, "C"),
		).From(users)
	})
	// Output:
	// postgresql: SELECT EXTRACT(YEAR FROM CURRENT_DATE), ("users"."name" COLLATE "C") FROM "users"
	// mysql: SELECT EXTRACT(YEAR FROM CURRENT_DATE), (`users`.`name` COLLATE `C`) FROM `users`
	// sqlite: error: squill: EXTRACT(field FROM ...) is not supported by dialect sqlite
	// oracle (12c+): error: squill: COLLATE is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: COLLATE is not supported by dialect oracle (11g)
}
