# squill

[![CI](https://github.com/denisaditya0/squill/actions/workflows/ci.yml/badge.svg)](https://github.com/denisaditya0/squill/actions/workflows/ci.yml)
[![Docs](https://img.shields.io/badge/docs-denisaditya0.github.io%2Fsquill-blue)](https://denisaditya0.github.io/squill/)

**Dialect-first SQL query builder for Go. Not an ORM.**

`squill` builds SQL from composable expression nodes. The target database is
pinned when you create the factory (`pg.Default`, `mysql.Default`,
`sqlite.Default`, `oracle.Default`, `oracle.V11`, or `squill.New(dialect)`), and
rendering happens once, top-down — so nested queries and CTEs number
placeholders correctly.

```go
import (
	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

var (
	Users = squill.T("users")
	ID    = squill.NewField[int64](Users, "id")
	Name  = squill.NewField[string](Users, "name")
	Email = squill.NewField[string](Users, "email")
)

q := pg.Select(ID, Name).
	From(Users).
	Where(Email.ILike("%bob%")).
	OrderBy(squill.Desc(ID).NullsLast()).
	Limit(10).Offset(20)

sql, args, err := q.ToSQL()
// SELECT "users"."id", "users"."name" FROM "users"
// WHERE "users"."email" ILIKE $1 ORDER BY "users"."id" DESC NULLS LAST
// LIMIT 10 OFFSET 20      args: ["%bob%"]
```

The same query through `mysql.Default`, `sqlite.Default`, `oracle.Default`, or
`oracle.V11` renders that dialect's quoting, placeholders and pagination. The
result is a plain `(sql, args)` pair for `database/sql` or any driver — you can
also use the low-level builder with no typed fields at all:

```go
sql, args, err := pg.Select("id", "name").From("users").
	Where(squill.Raw("active = ?", true)).
	ToSQL()
```

## Layout

- `squill` — core AST, builders (`Select`, `Insert`, `Update`, `Delete`, `Union`, `CTE`) and dialects
  (`Postgres`, `MySQL`, `SQLite`, `Oracle12`, `Oracle11`; `Oracle` = `Oracle12`)
- `squill/pg`, `squill/mysql`, `squill/sqlite`, `squill/oracle` — dialect-bound entry
  points (`oracle.Default`/`V12` = 12c+, `oracle.V11` = 11g ROWNUM pagination)

## Dialect differences handled

| Concern | PostgreSQL | MySQL | SQLite | Oracle 12c+ | Oracle 11g |
|---|---|---|---|---|---|
| Placeholders | `$1` | `?` | `?` | `:1` | `:1` |
| Quoting | `"x"` | `` `x` `` | `"x"` | `"x"` | `"x"` |
| `ILIKE` | native | `LOWER() LIKE LOWER()` | `LOWER() LIKE LOWER()` | `LOWER() LIKE LOWER()` | `LOWER() LIKE LOWER()` |
| `NULLS FIRST/LAST` | native | leading `IS NULL` sort key | native | native | native |
| `LIMIT/OFFSET` | `LIMIT n OFFSET m` | `LIMIT n OFFSET m` (offset-only: `LIMIT 18446744073709551615 OFFSET m`) | `LIMIT n OFFSET m` (offset-only: `LIMIT -1 OFFSET m`) | `OFFSET m ROWS FETCH NEXT n ROWS ONLY` | nested `ROWNUM` emulation |
| `RETURNING` | native | `UnsupportedError` | native (3.35+) | `UnsupportedError` | `UnsupportedError` |
| Table alias `AS` | yes | yes | yes | omitted | omitted |
| Recursive CTE keyword | `WITH RECURSIVE` | `WITH RECURSIVE` | `WITH RECURSIVE` | `WITH` (no keyword) | `WITH` (no keyword) |
| `RIGHT` / `FULL JOIN` | native | `RIGHT` only (`FULL` → `UnsupportedError`) | native (3.39+) | native | native |

Pagination limits/offsets are inlined as numeric literals (`uint64`, so safe);
this also sidesteps Oracle 12.1 bind quirks in `row_limiting_clause`.

## Notes

- Typed fields: `squill.NewField[T](table, "col")` gives
  `Eq/Ne/Gt/Gte/Lt/Lte/In/NotIn/EqField/IsNull/IsNotNull/Like/ILike/InQuery`
  with `T`-checked values.
- `And/Or` drop `nil` args; an empty result makes `Where` disappear entirely.
- Values are always bound; `Raw("...", args...)` is the explicit escape hatch
  (`??` for a literal `?`; arg/placeholder mismatch is an error).
- `RETURNING` renders fields unqualified (`RETURNING "id"`).
- Plain strings in projections / `From` / `Where` are raw SQL; values passed to
  `Insert.Values` / `Update.Set` are bound parameters.

## Roadmap

- `cmd/squill-gen`: jOOQ-style schema codegen from a DSN
  (`-dialect postgres -dsn ... -pkg dbschema -out schema_gen.go`), plus offline
  DDL mode later.
- Generated row structs and scan plans.
- Optional execution/fetch layer (`Fetch[T]`, transactions, batch).
- More nodes: window functions, upsert (`ON CONFLICT` / `ON DUPLICATE KEY` /
  `MERGE`), `LATERAL`, set-operation branches with parentheses.

Run `go test ./...` from this directory.
