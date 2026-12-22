// Package squill is a dialect-first, AST-based SQL query builder for Go. It is
// not an ORM: it builds SQL, and rendering is the whole job.
//
// # How it works
//
// A query is a tree of expression nodes. Nothing in the tree knows about a
// database: the target dialect is fixed when the factory is created - pg.Default,
// mysql.Default, sqlite.Default, oracle.Default, oracle.V11,
// squill.New(squill.Postgres) or a dialect from NewDialect - and is resolved
// once, top-down, at render time. There is exactly one render pass, so nested
// queries and CTEs number placeholders continuously ($1, $2, ...).
//
// # Trust boundaries
//
//   - Values are always bound, never formatted into SQL. Pagination counts are
//     uint64 and inlined, which is type-safe and avoids Oracle 12.1 bind quirks.
//   - Identifiers come from code-defined Table and Field values; user input
//     never reaches an identifier position.
//   - Raw and RawSQL text, function names and type names are constants in your
//     code, never request data.
//   - A feature the dialect lacks is emulated only when the rewrite is
//     deterministic (ILIKE as LOWER(...) LIKE LOWER(...)); otherwise ToSQL
//     returns *UnsupportedError. Nothing is silently dropped or approximated.
//   - The dialect is fixed at construction, so ToSQL takes no dialect argument
//     and cannot emit a statement for a different database than the one you
//     built it for.
//
// # Example
//
//	var (
//		Users = squill.T("users")
//		ID    = squill.NewField[int64](Users, "id")
//		Email = squill.NewField[string](Users, "email")
//	)
//
//	q := pg.Select(ID, Email).From(Users).Where(Email.ILike("%bob%")).Limit(10)
//	sql, args, err := q.ToSQL()
//	// SELECT "users"."id", "users"."email" FROM "users"
//	// WHERE "users"."email" ILIKE $1 LIMIT 10
//	// args: ["%bob%"]
//
// # Dialects
//
// PostgreSQL, MySQL, SQLite, Oracle 12c+ (oracle.Default) and Oracle 11g
// (oracle.V11) are built in; NewDialect builds and validates a custom one.
// Feature support lives in a single table (featureSupport in features.go): read
// it with SupportMatrix or render it with SupportMatrixMarkdown, and unknown
// cells are rejected at Build time rather than defaulted.
//
// # Executing
//
// Rendering stops at ToSQL. The optional squill/exec package runs statements and
// scans rows through database/sql: Exec/Query/QueryRow, WithTx and Savepoint,
// All/Fetch, Prepare/Stmt, StructScan and ExecBatch. Transactions belong to exec;
// locking clauses such as FOR UPDATE belong to the builders.
//
// Both packages have zero third-party dependencies.
//
// # Further reading
//
//   - Reference (statements, clauses, expressions, functions):
//     https://github.com/denisaditya0/squill/blob/main/docs/reference.md
//   - Security contract and review checklist:
//     https://github.com/denisaditya0/squill/blob/main/docs/security.md
//   - Guides, catalog and generated examples:
//     https://denisaditya0.github.io/squill/
package squill
