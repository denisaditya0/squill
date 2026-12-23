# squill

[![CI](https://github.com/denisaditya0/squill/actions/workflows/ci.yml/badge.svg)](https://github.com/denisaditya0/squill/actions/workflows/ci.yml)
[![Docs](https://img.shields.io/badge/docs-denisaditya0.github.io%2Fsquill-blue)](https://denisaditya0.github.io/squill/)
[![pkg.go.dev](https://pkg.go.dev/badge/github.com/denisaditya0/squill.svg)](https://pkg.go.dev/github.com/denisaditya0/squill)
[![Go Report Card](https://goreportcard.com/badge/github.com/denisaditya0/squill)](https://goreportcard.com/report/github.com/denisaditya0/squill)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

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

### Literal SQL for text-only paths (`ToRawSQL`)

`ToSQL()` always returns placeholders plus args. For a text-only transport,
`EXPLAIN`, logging or replay, `stmt.ToRawSQL()` (or `squill.ToRawSQL(stmt)`)
renders the statement with each bound value inlined as a dialect-correct
literal:

```go
sql, err := pg.Select(ID, Name).From(Users).
	Where(Email.Eq("o'brien")).ToRawSQL()
// SELECT "users"."id", "users"."name" FROM "users"
// WHERE "users"."email" = 'o''brien'
```

It fails closed (error, no SQL) for values without a safe literal (NUL;
PostgreSQL backslash; MySQL non-ASCII; Oracle booleans; `time.Time`, slices,
custom types, non-finite floats), renders `[]byte` as the dialect hex literal,
inlines shared binds at every occurrence, and skips the bind-parameter budget
while keeping the IN-list cap and Oracle's 64 KB text cap. `ToSQL()` remains
the execution path for bind-capable transports. See
[`docs/reference.md`](docs/reference.md) and [`docs/security.md`](docs/security.md).

### Dialect helpers, types, upserts and nested queries

```go
import (
	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

users := squill.T("users")
id := squill.NewField[int64](users, "id")
name := squill.NewField[string](users, "name")
meta := squill.NewField[string](users, "meta")

// Schema-qualified table + PostgreSQL type/expression helpers:
appUsers := squill.TIn("app", "users")
appName := squill.NewField[string](appUsers, "name")
appMeta := squill.NewField[string](appUsers, "meta")
pg.Default.Select(pg.JSONGetText(appMeta, "profile")).From(appUsers).
	Where(pg.RegexMatch(appName, "^a"))
// SELECT ("app"."users"."meta" ->> $1::text) FROM "app"."users"
// WHERE ("app"."users"."name" ~ $2)

db.CreateTable("app.users").
	Column("id", squill.BigInt).PrimaryKey().
	Column("meta", pg.JSONB) // dialect type constants: pg.JSONB, pg.TextArray, mysql.Uint32, oracle.TimestampWithTimeZone, ...

// Portable regex: PG ~, MySQL/Oracle REGEXP_LIKE, SQLite unsupported:
squill.RegexMatch(name, "^a")

// Conditional upsert (PG/SQLite/Oracle; MySQL unsupported):
pg.Default.InsertInto(users).Columns("email", "name").Values("a@x", "A").
	OnConflict("email").DoUpdate("name").
	Where(squill.Existing[bool]("active").Eq(true))

// Scalar subquery as a typed Value[T]:
orders := squill.T("orders")
orderUser := squill.NewField[int64](orders, "user_id")
squill.Scalar[int64](pg.Default.Select(squill.CountStar()).From(orders).Where(orderUser.EqField(id)))
```

More in [`docs/reference.md`](docs/reference.md):
nested `Scalar[T]`/`Subquery`, tuple `IN`, `LIKE ... ESCAPE` + `EscapeLike`,
`IS UNKNOWN`, `INTERSECT ALL`/`EXCEPT ALL`, join `USING`/`NATURAL`, table
constraints (`PRIMARY KEY`/`UNIQUE`/`FOREIGN KEY`/`CHECK`), partial/`IF NOT
EXISTS` indexes, and per-dialect `pg`/`mysql`/`sqlite`/`oracle` expression
helpers (`JSONGet*`, `JSONExtract`, `RegexpLike`, `TextSearchMatch`, ...).

## Functions and the function matrix (`0.4.3`, §2.7)

The matrix resolves existing scalar helpers and the semantic `Least`/`DateTrunc`
helpers; dialect-only helpers (`pg.ToChar`, `oracle.ToChar`, ...) stay owned by
their packages and appear as owner-only matrix rows with gap entries elsewhere.

The function matrix makes portability data, like `featureSupport` does for
clauses. The call site states *what* a function means (`squill.Least(a, b)`,
`squill.DateTrunc(squill.DateDay, ts)`); the dialect's cell decides *how* it
renders:

- `native` - same documented semantics, emitted in the dialect's spelling;
- `emulated` - a core-owned deterministic rewrite, proven by conformance;
- `unsupported` - `*UnsupportedFunctionError` at `ToSQL` (fail closed), with a
  gap entry carrying the reason and a valid alternate. A similar name with
  different NULL/format/unit semantics is never mapped silently.

Dialect-only helpers (`pg.ToChar`, `oracle.ToDate`, `pg.GenRandomUUID`, ...) stay
in their dialect package, wrapped in `Owned(...)`: rendering through another
factory fails with `*DialectMismatchError`. The gap entry names them as the
alternate; the matrix never calls them.

```text
core semantic call                  squill.Least(a, b) -> funcCall{FunctionLeast, [a, b]}
                                          |
                                    ToSQL() -> ctx{dialect}
                                          |
                        resolveFunction(dialect, FunctionLeast)
       +----------------------------------+----------------------------------+
       |                                  |                                  |
 built-in cell            NewDialect/Derive .Functions      hand-written Dialect
 funcSupport[id][fn]      d.functionCells[fn] (own first,   (no table -> fallback)
                          then inherited base cells)
  | Native   -> emit name via ctx    | Native{Name} -> emit via ctx     | portable helper -> standard name
  | Emulated -> core rewrite via ctx | None         -> unsupported       | semantic helper -> unsupported
  | None     -> unsupported          | Emulated     -> Build() error

dialect-owned helper                pg.ToChar(ts, fmt) -> Owned(pg, "pg.ToChar", inner)
(used only when semantics differ)         |
                                    ToSQL() -> sameDialectFamily(owner, d)?
                                       yes -> render inner via ctx
                                       no  -> *DialectMismatchError{Helper, Owner, Dialect}
```

Custom dialects opt in with data only (validated at `Build`: valid `Function`
id and SQL-identifier `Name`, no custom emitters). Derived dialects copy a
built-in or `NewDialect` base without mutating it and add missing cells on
their own instance; `SemanticFunc` calls a matrix id from a user-side typed
helper:

```go
d, err := squill.NewDialect("mssql").
	Quote(...).Placeholder(...).Pagination(...).
	Features(features).Types(types).
	Functions(map[squill.Function]squill.FunctionCell{
		squill.FunctionLeast: {Level: squill.SupportNative, Name: "LEAST"},
		// omitted FunctionDateTrunc -> SupportNone (fail closed)
	}).
	Build()

ext, err := squill.DeriveDialect(squill.Postgres).
	Functions(map[squill.Function]squill.FunctionCell{
		"greatest": {Level: squill.SupportNative, Name: "GREATEST"},
	}).
	Build()
myPG := squill.New(ext)
_ = myPG.Select(squill.SemanticFunc[int64]("greatest", score, 0)) // GREATEST("score", $1)
```

User-defined ids stay out of `AllFunctions`/`FunctionMatrix()`; plain
`pg.Default` and other dialects without the cell fail closed with
`*UnsupportedFunctionError`. Nested statements from a different dialect
identity (for example `pg.Default` inside `myPG`) fail closed with
`*DialectMismatchError`; derived dialects keep the base built-in family for
`Owned` helpers while user-owned helpers match only their own instance. See
[`docs/dialect-ownership.md`](docs/dialect-ownership.md).

A new dialect answers with a complete row of cells (`SupportNone` where no
equivalent exists) plus dialect-owned helpers for genuinely different behavior.
Full policy and gap-register rules:
[`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) §2.7 and
[`docs/dialect-ownership.md`](docs/dialect-ownership.md).

## Install

```sh
go get github.com/denisaditya0/squill@v0.4.4
```

Core has zero third-party dependencies; `squill/exec` and `squill/gen` use only
the standard library. Requires **Go 1.27+**. Release history:
[`CHANGELOG.md`](CHANGELOG.md).

## Docs

- [`docs/reference.md`](docs/reference.md) - public surface map (statements → clauses → expressions → functions) and emulation notes
- [`docs/roadmap.md`](docs/roadmap.md) - ordered `0.2.x` → `0.8.x` plan; [`CHANGELOG.md`](CHANGELOG.md) - releases and versioning
- [`docs/security.md`](docs/security.md) — trust boundaries, whitelisting pattern, sharp edges, review checklist; [`docs/dialect-ownership.md`](docs/dialect-ownership.md) - dialect-helper ownership policy
- [`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md), [`docs/handoff-scoped-fields.md`](docs/handoff-scoped-fields.md), [`docs/handoff-literal-sql.md`](docs/handoff-literal-sql.md), [`docs/handoff-lint.md`](docs/handoff-lint.md), [`docs/handoff-dialect-extension.md`](docs/handoff-dialect-extension.md), [`docs/handoff-0.4.0.md`](docs/handoff-0.4.0.md) - candidate specs and release kickoffs
- [`docs/codegen.md`](docs/codegen.md), [`docs/adding-a-dialect.md`](docs/adding-a-dialect.md), [`docs/adding-a-node.md`](docs/adding-a-node.md), [`docs/templates/`](docs/templates/) - extension guides
- [`AGENTS.md`](AGENTS.md) - contributor/agent ground rules; [`docs/audit-0.3.7.md`](docs/audit-0.3.7.md) - security/perf audit + dispositions
- [`catalog/SOURCES.md`](catalog/SOURCES.md) - construct/function inventory sources; `catalog/constructs.json` + `catalog/functions/*.json` are the snapshots
- Landing page <https://denisaditya0.github.io/squill/> · catalog <https://denisaditya0.github.io/squill/catalog.html> · functions <https://denisaditya0.github.io/squill/functions.html> · examples <https://denisaditya0.github.io/squill/examples.html> · coverage <https://denisaditya0.github.io/squill/coverage.html> (`coverage.txt` alongside)
- **Pages are auto-generated** by `cmd/site` in CI (`index.html`, `catalog.html`, `functions.html`, `examples.html`, `coverage.html` built into `_site/` from `features.go`, `func_matrix.go`, `catalog/` and `coverage.out`). No generated HTML is committed; edit `internal/site/templates/` only for layout/content changes.

## Layout

- core `squill` - AST, builders (`Select`, `Insert`, `Update`, `Delete`, `Union`, `CTE`, DDL), dialects (`Postgres`, `MySQL`, `SQLite`, `Oracle12`, `Oracle11`), capability matrix (`features.go`)
- `squill/pg`, `squill/mysql`, `squill/sqlite`, `squill/oracle` - dialect-bound entry points and owned helpers (`oracle.Default`/`V12` = 12c+, `oracle.V11` = 11g ROWNUM pagination)
- `squill/exec` - optional `database/sql` execution, transactions, preparing, scanning and batching
- `squill/gen` + `cmd/squill-gen` - schema/row code generation from JSON, DDL, harvest snapshots or a live DSN; see [`docs/codegen.md`](docs/codegen.md)
- everything else (`catalog/`, `internal/*`, `cmd/*`, `scripts/`) - validation, Pages site, conformance and corpus tooling; see [`AGENTS.md`](AGENTS.md)

## Dialect support matrix

Single source of truth: `featureSupport` in `features.go`; read it with
`squill.SupportMatrix()` or render it with `squill.SupportMatrixMarkdown()`.
Levels: `native` = emitted as-is, `emulated` = deterministic core rewrite,
`unsupported` = `*UnsupportedError`.

<!-- support-matrix:start -->
| Feature | postgresql | mysql | sqlite | oracle (12c+) | oracle (11g) |
|---|---|---|---|---|---|
| ILIKE | native | emulated | emulated | emulated | emulated |
| RETURNING | native | unsupported | native | unsupported | unsupported |
| NULLS FIRST/LAST | native | emulated | native | native | native |
| RIGHT JOIN | native | native | native | native | native |
| FULL OUTER JOIN | native | unsupported | native | native | native |
| AS for table aliases | native | native | native | emulated | emulated |
| RECURSIVE keyword | native | native | native | emulated | emulated |
| aggregate FILTER (WHERE ...) | native | emulated | native | emulated | emulated |
| ORDER BY inside aggregate | native | unsupported | native | unsupported | unsupported |
| WITHIN GROUP (ORDER BY ...) | native | unsupported | unsupported | native | native |
| window functions (OVER) | native | native | native | native | native |
| GROUPS window frame | native | unsupported | native | unsupported | unsupported |
| named WINDOW clause | native | native | native | native | unsupported |
| window frame EXCLUDE | native | unsupported | native | unsupported | unsupported |
| IGNORE/RESPECT NULLS (window functions) | unsupported | unsupported | unsupported | native | native |
| RANGE frame with INTERVAL bounds | native | native | unsupported | native | native |
| ARRAY_AGG | native | unsupported | unsupported | unsupported | unsupported |
| JSON aggregation (JSON_AGG / JSON_ARRAYAGG) | native | native | native | native | unsupported |
| BOOL_AND / BOOL_OR | native | unsupported | unsupported | unsupported | unsupported |
| GROUPING() | native | native | unsupported | native | native |
| COLLATE | native | native | native | unsupported | unsupported |
| AT TIME ZONE | native | unsupported | unsupported | native | native |
| EXTRACT(field FROM ...) | native | native | unsupported | native | native |
| INTERVAL value literals | native | unsupported | unsupported | native | native |
| bitwise operators (& | ~ << >>) | native | native | native | unsupported | unsupported |
| bitwise XOR | native | native | unsupported | unsupported | unsupported |
| ON CONFLICT ... WHERE (partial index predicate) | native | unsupported | native | unsupported | unsupported |
| ALTER COLUMN type | native | native | unsupported | native | native |
| ALTER COLUMN SET/DROP DEFAULT | native | native | unsupported | native | native |
| ALTER COLUMN SET/DROP NOT NULL | native | unsupported | unsupported | native | native |
| ALTER TABLE ADD CONSTRAINT | native | native | unsupported | native | native |
| ALTER TABLE DROP CONSTRAINT | native | native | unsupported | native | native |
| ALTER TABLE RENAME TO | native | native | native | native | native |
| CREATE OR REPLACE VIEW | native | native | unsupported | native | native |
| CREATE VIEW IF NOT EXISTS | unsupported | unsupported | native | unsupported | unsupported |
| DROP VIEW IF EXISTS | native | native | native | unsupported | unsupported |
| CREATE SEQUENCE | native | unsupported | unsupported | native | native |
| DROP SEQUENCE | native | unsupported | unsupported | native | native |
| DROP SEQUENCE IF EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| CREATE TABLE AS SELECT | native | native | native | native | native |
| CREATE TEMPORARY TABLE | native | native | native | native | native |
| generated columns | native | native | native | native | native |
| expression indexes | native | native | native | native | native |
| DESC index columns | native | native | native | native | native |
| index INCLUDE columns | native | unsupported | unsupported | unsupported | unsupported |
| INSERT IGNORE | unsupported | native | native | unsupported | unsupported |
| REPLACE INTO | unsupported | native | native | unsupported | unsupported |
| ALTER TABLE ADD COLUMN IF NOT EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| ALTER TABLE DROP COLUMN IF EXISTS | native | unsupported | unsupported | unsupported | unsupported |
| DROP TABLE CASCADE | native | unsupported | unsupported | native | native |
| NEXTVAL / CURRVAL | native | unsupported | unsupported | native | native |
| index USING method | native | native | unsupported | unsupported | unsupported |
| CREATE INDEX CONCURRENTLY | native | unsupported | unsupported | unsupported | unsupported |
| WITH CHECK OPTION | native | native | unsupported | native | native |
| CREATE SCHEMA | native | native | unsupported | unsupported | unsupported |
| CREATE SCHEMA IF NOT EXISTS | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA IF EXISTS | native | native | unsupported | unsupported | unsupported |
| DROP SCHEMA CASCADE | native | unsupported | unsupported | unsupported | unsupported |
| CTE SEARCH FIRST BY | native | unsupported | unsupported | native | native |
| CTE CYCLE | unsupported | unsupported | unsupported | native | native |
| CTE CYCLE ... USING (PostgreSQL) | native | unsupported | unsupported | unsupported | unsupported |
| SELECT ... INTO | native | unsupported | unsupported | unsupported | unsupported |
| IDENTITY / AUTO_INCREMENT columns | native | native | emulated | native | unsupported |
| CREATE TABLE IF NOT EXISTS | native | native | native | unsupported | unsupported |
| boolean literals | native | native | native | emulated | emulated |
| upsert (ON CONFLICT / ON DUPLICATE KEY / MERGE) | native | native | native | emulated | emulated |
| upsert DO NOTHING | native | unsupported | native | unsupported | unsupported |
| upsert DO UPDATE ... WHERE | native | unsupported | native | native | native |
| upsert ON CONSTRAINT target | native | unsupported | unsupported | unsupported | unsupported |
| multi-row INSERT VALUES (...), (...) | native | native | native | emulated | emulated |
| IS DISTINCT FROM | native | emulated | native | emulated | emulated |
| IS TRUE / IS FALSE | native | native | native | emulated | emulated |
| IS UNKNOWN | native | native | emulated | emulated | emulated |
| regular expression match (~ / REGEXP_LIKE) | native | native | unsupported | native | native |
| DROP TABLE IF EXISTS | native | native | native | unsupported | unsupported |
| TRUNCATE TABLE | native | native | unsupported | native | native |
| CREATE INDEX IF NOT EXISTS | native | unsupported | native | unsupported | unsupported |
| partial index (WHERE) | native | unsupported | native | unsupported | unsupported |
| DROP INDEX IF EXISTS | native | unsupported | native | unsupported | unsupported |
| FOREIGN KEY implicit target (omit referenced columns) | native | unsupported | native | native | native |
| FOREIGN KEY ON UPDATE | native | native | native | unsupported | unsupported |
| FOREIGN KEY ON DELETE RESTRICT/SET DEFAULT/NO ACTION | native | native | native | unsupported | unsupported |
| INSERT DEFAULT VALUES | native | emulated | native | unsupported | unsupported |
| UPDATE ... FROM | native | unsupported | native | unsupported | unsupported |
| DELETE ... USING | native | unsupported | unsupported | unsupported | unsupported |
| CTE MATERIALIZED hint | native | unsupported | native | unsupported | unsupported |
| DISTINCT ON | native | unsupported | unsupported | unsupported | unsupported |
| SELECT ... FOR UPDATE | native | native | unsupported | native | native |
| SELECT ... FOR SHARE | native | native | unsupported | unsupported | unsupported |
| SKIP LOCKED | native | native | unsupported | native | native |
| NOWAIT | native | native | unsupported | native | native |
| FOR NO KEY UPDATE | native | unsupported | unsupported | unsupported | unsupported |
| FOR KEY SHARE | native | unsupported | unsupported | unsupported | unsupported |
| FOR UPDATE OF | native | native | unsupported | native | native |
| FOR UPDATE WAIT n | unsupported | unsupported | unsupported | native | native |
| FETCH FIRST ... WITH TIES | native | unsupported | unsupported | native | unsupported |
| GROUP BY ROLLUP | native | native | unsupported | native | native |
| GROUP BY CUBE | native | unsupported | unsupported | native | native |
| GROUP BY GROUPING SETS | native | unsupported | unsupported | native | native |
| LATERAL derived table | native | native | unsupported | unsupported | unsupported |
| UPDATE ... JOIN | unsupported | native | unsupported | unsupported | unsupported |
| parenthesized set-op branches | native | native | unsupported | native | native |
| INTERSECT ALL / EXCEPT ALL | native | native | unsupported | unsupported | unsupported |
| EXCEPT set operator (MINUS on Oracle) | native | native | native | emulated | emulated |
| VALUES statement | native | emulated | native | unsupported | unsupported |
| ANY / ALL / SOME | native | native | unsupported | native | native |
| ADD COLUMN keyword | native | native | native | emulated | emulated |
| multiple ALTER TABLE actions | native | native | unsupported | unsupported | unsupported |
| row value comparisons | native | native | native | unsupported | unsupported |
| GROUP BY column positions | native | native | native | unsupported | unsupported |
| ALTER TABLE combined RENAME COLUMN | unsupported | native | unsupported | unsupported | unsupported |
<!-- support-matrix:end -->

Notes:

- Pagination numbers are inlined as `uint64` literals (also avoids Oracle 12.1
  `row_limiting_clause` bind quirks); Oracle 11g wraps in `ROWNUM`.
- `RETURNING` renders fields unqualified (`RETURNING "id"`); `ILIKE` emulation is
  `LOWER(col) LIKE LOWER(?)`; Oracle omits `AS` for table aliases and `RECURSIVE`.
- SQLite version notes: `RETURNING` needs 3.35+, `FULL`/`RIGHT JOIN` needs 3.39+.
- Per-feature details and examples: [`docs/reference.md`](docs/reference.md).

## Executing statements and transactions (`squill/exec`)

## Executing statements and transactions (`squill/exec`)

Core stays pure `(sql, args)`. The optional `exec` package runs any
`squill.Statement` (`Select`/`Insert`/`Update`/`Delete`/`Union`/`RawSQL`) and
groups statements in transactions:

```go
err = exec.WithTx(ctx, db, func(tx *exec.Tx) error {
	if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("bob")); err != nil {
		return err
	}
	return tx.Savepoint(ctx, "s1") // plus tx.RollbackTo(ctx, "s1")
})
```

Also available: `Exec`/`Query`/`QueryRow`, `Prepare`/`Stmt`, `StmtCache`,
`All`/`Fetch`/`QueryRowScan`, `StructScan[T]`/`StructAll[T]`/`StructOne[T]` (`db`
tags, embedded structs, NULL fields) and `ExecBatch`. Runners are `*sql.DB`,
`*sql.Conn`, `*sql.Tx` or the `Runner`/`RowQuerier` interfaces. Builders expose
`Clone()` for template reuse. See [`docs/reference.md`](docs/reference.md).

## Notes

- Typed fields: `squill.NewField[T](table, "col")` gives `Eq/Ne/Gt/Gte/Lt/Lte/In/NotIn/EqField/IsNull/IsNotNull/Like/ILike/InQuery` with `T`-checked values; see [`docs/reference.md`](docs/reference.md).
- `And`/`Or` drop `nil` args; an empty result makes `Where` disappear entirely.
- Values are always bound by default; `ToRawSQL()`/`squill.ToRawSQL(stmt)` is the explicit opt-in literal renderer for text-only transports/logging (fail closed per value kind, never a replacement for `ToSQL` on bind-capable paths); `Raw("...", args...)` is the explicit raw-SQL escape hatch (`??` for a literal `?`; arg/placeholder mismatch is an error).
- Plain strings in projections / `From` / `Where` are raw SQL; values passed to `Insert.Values` / `Update.Set` are bound parameters.

## Roadmap

Catalog constructs: **230/230 implemented (100%)** across PostgreSQL, MySQL,
SQLite and Oracle 12c+/11g - see the live catalog page. Full release history is
in [`CHANGELOG.md`](CHANGELOG.md); the ordered plan, survey and candidate specs
are in [`docs/roadmap.md`](docs/roadmap.md).

- **Released**: `0.3.x` codegen (`cmd/squill-gen` + `squill/gen`), `v0.4.0`
  (parameter budgets, `InChunked`/`InsertBuilder.Chunked`, real-engine
  conformance), `v0.4.1` (factory capability accessor, nil-safe `ToSQL`),
  `v0.4.2` (port-feedback API additions, scoped fields, `Cast`/`Op` hardening),
  `v0.4.3` (dialect helper ownership, checked column metadata, typed DML
  assignments, typed output aliases and the function matrix including
  `Least`/`DateTrunc` and dialect-only rows). See
  [`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) and
  [`docs/dialect-ownership.md`](docs/dialect-ownership.md).
- **`0.4.4` released**: literal/raw SQL rendering `ToRawSQL`
  ([`docs/handoff-literal-sql.md`](docs/handoff-literal-sql.md)).
- **`0.4.5` implemented on main (awaiting approval/tag; last `0.4.x` core
  slice)**: derived dialects, user-supplied function cells and factory-mixing
  errors ([`docs/handoff-dialect-extension.md`](docs/handoff-dialect-extension.md)).
- **`0.5.x`-`0.8.x`**: migrations and portability reports; SQL-first
  import/advisor (optional module, also home to the static-analysis/`squill-lint`
  rules - [`docs/handoff-lint.md`](docs/handoff-lint.md)); dialect expansion
  (SQL Server/MariaDB/DuckDB) through the custom-dialect builder; agent-facing
  guardrails (idea). Details in
  [`docs/roadmap.md`](docs/roadmap.md).

Run `go test ./...` from this directory.
