package squill_test

import (
	"github.com/denisaditya0/squill"
)

func Example_queriesCTEMaterialized() {
	users := squill.T("users")
	usersID := squill.NewField[int64](users, "id")
	usersActive := squill.NewField[bool](users, "active")

	printDialects(func(db *squill.DB) squill.Statement {
		cte := db.With("active_users", db.Select(usersID).From(users).Where(usersActive.Eq(true))).Materialized()
		return db.Select(usersID).From(cte.Ref()).With(cte)
	})
	// Output:
	// postgresql: WITH "active_users" AS MATERIALIZED (SELECT "users"."id" FROM "users" WHERE "users"."active" = $1) SELECT "users"."id" FROM "active_users" | args=[true]
	// mysql: error: squill: CTE MATERIALIZED hint is not supported by dialect mysql
	// sqlite: WITH "active_users" AS MATERIALIZED (SELECT "users"."id" FROM "users" WHERE "users"."active" = ?) SELECT "users"."id" FROM "active_users" | args=[true]
	// oracle (12c+): error: squill: CTE MATERIALIZED hint is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: CTE MATERIALIZED hint is not supported by dialect oracle (11g)
}

func Example_queriesCTESearch() {
	printDialects(func(db *squill.DB) squill.Statement {
		q := db.UnionAll(
			db.Select(squill.Raw("1 AS n")),
			db.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
		)
		cte := db.WithRecursive("nums", q).SearchDepthFirst([]string{"n"}, "ord")
		return db.Select(squill.Raw("n"), squill.Raw("ord")).From(cte.Ref()).With(cte)
	})
	// Output:
	// postgresql: WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" SELECT n, ord FROM "nums"
	// mysql: error: squill: CTE SEARCH FIRST BY is not supported by dialect mysql
	// sqlite: error: squill: CTE SEARCH FIRST BY is not supported by dialect sqlite
	// oracle (12c+): WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" SELECT n, ord FROM "nums"
	// oracle (11g): WITH "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) SEARCH DEPTH FIRST BY "n" SET "ord" SELECT n, ord FROM "nums"
}

func Example_queriesCTECycle() {
	printDialects(func(db *squill.DB) squill.Statement {
		q := db.UnionAll(
			db.Select(squill.Raw("1 AS n")),
			db.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
		)
		cte := db.WithRecursive("nums", q).
			Cycle([]string{"n"}, "is_cycle", true, false).
			CycleUsing("path")
		return db.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
	})
	// Output:
	// postgresql: WITH RECURSIVE "nums" AS (SELECT 1 AS n UNION ALL SELECT n + 1 FROM "nums" WHERE n < 3) CYCLE "n" SET "is_cycle" TO TRUE DEFAULT FALSE USING "path" SELECT n FROM "nums"
	// mysql: error: squill: CTE CYCLE ... USING (PostgreSQL) is not supported by dialect mysql
	// sqlite: error: squill: CTE CYCLE ... USING (PostgreSQL) is not supported by dialect sqlite
	// oracle (12c+): error: squill: CTE CYCLE ... USING (PostgreSQL) is not supported by dialect oracle (12c+)
	// oracle (11g): error: squill: CTE CYCLE ... USING (PostgreSQL) is not supported by dialect oracle (11g)
}
