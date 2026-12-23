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

### Dialect helpers, types, upserts and nested queries (`0.2.x`)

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

## Install

```sh
go get github.com/denisaditya0/squill@v0.2.11
```

Core has zero third-party dependencies; `squill/exec` uses only the standard
library. Both require **Go 1.27+** (since `v0.2.11`; `v0.2.10` and earlier
accepted Go 1.24). Release history: [`CHANGELOG.md`](CHANGELOG.md).

## Docs

- [`CHANGELOG.md`](CHANGELOG.md) - releases, `0.1.x` hardening plan, versioning
- [`AGENTS.md`](AGENTS.md) - contributor/agent ground rules and playbooks
- [`docs/reference.md`](docs/reference.md) - public surface map (statements → clauses → expressions → functions) and coverage map
- [`docs/roadmap.md`](docs/roadmap.md) - cross-language SQL-builder survey and the ordered `0.2.x` → `0.8.x` plan (`0.3.x` codegen → `0.4.x` pre-1.0 hardening + conformance → `0.5.x` migrations → `0.6.0` SQL-first import/advisor → `0.7.0` dialect expansion → `0.8.x` agent-facing guardrails)
- [`docs/handoff-0.4.0.md`](docs/handoff-0.4.0.md) - `0.4.0` kickoff: parameter budget, typed conditions, conformance module, deferred audit fixes
- [`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) - port-feedback API additions: `0.4.2` shipped the `Ordinal`, typed `Null[T]`, optional-filter helpers/bind reuse, statement kind and `Cast`/`Op` hardening work (2.1-2.5, 2.10-2.11); 2.6 output aliases, 2.8 typed DML assignments and 2.9 checked column metadata landed in `0.4.3`, with 2.7 function matrix still open
- [`docs/handoff-scoped-fields.md`](docs/handoff-scoped-fields.md) - `0.4.3` candidate (priority): scoped fields for nested queries/subqueries (derived-table handles, projection-aware fields, ambiguity checks)
- [`docs/handoff-row-mapping.md`](docs/handoff-row-mapping.md) - `0.4.4` candidate: single-source schema/row mapping for JSON transports (struct-first or schema-first generation, `db`-tag map-row scanner + decoders)
- [`docs/handoff-literal-sql.md`](docs/handoff-literal-sql.md) - `0.4.5` candidate (security-gated, unscheduled): literal/raw SQL rendering `ToRawSQL` via an inline dialect render mode
- [`docs/audit-0.3.7.md`](docs/audit-0.3.7.md) - security/performance audit of `0.3.7`, fixes in `0.3.8`, deferred `0.4.0` items
- [`docs/codegen.md`](docs/codegen.md) - `cmd/squill-gen` specification and shipped `0.3.x` slices (JSON/DDL/live sources, type mapping, output contract, L0-L3 test layers)
- [`docs/security.md`](docs/security.md) — trust boundaries, whitelisting pattern, sharp edges, review checklist
- [`docs/adding-a-dialect.md`](docs/adding-a-dialect.md), [`docs/adding-a-node.md`](docs/adding-a-node.md), [`docs/templates/`](docs/templates/)
- Landing page: <https://denisaditya0.github.io/squill/> · catalog & progress: <https://denisaditya0.github.io/squill/catalog.html> · live coverage: <https://denisaditya0.github.io/squill/coverage.html> · coverage text: <https://denisaditya0.github.io/squill/coverage.txt>
- [`catalog/SOURCES.md`](catalog/SOURCES.md) — construct inventory + harvest queries (PostgreSQL `pg_proc`, SQLite `PRAGMA function_list`, Oracle `V$SQLFN_METADATA`, MySQL help topics)
- **Pages are auto-generated** by `cmd/site` in the Pages workflow (`index.html`, `catalog.html`, `coverage.html`/`coverage.txt` built into `_site/` from `features.go`, `catalog/` and `coverage.out`). No generated HTML is committed; edit `internal/site/templates/` only for layout changes.

## Layout

- `squill` — core AST, builders (`Select`, `Insert`, `Update`, `Delete`, `Union`, `CTE`) and dialects
  (`Postgres`, `MySQL`, `SQLite`, `Oracle12`, `Oracle11`; `Oracle` = `Oracle12`)
- `squill/pg`, `squill/mysql`, `squill/sqlite`, `squill/oracle` — dialect-bound entry
  points (`oracle.Default`/`V12` = 12c+, `oracle.V11` = 11g ROWNUM pagination)
- `features.go` — single source of truth for dialect capabilities
- `squill/exec` - optional execution layer: `Exec`/`Query`/`QueryRow` over any
  `Statement`, `WithTx`/`WithTxOptions` transactions, `Savepoint`/`RollbackTo`,
  `All`/`Fetch`/`QueryRowScan`, `Prepare`/`Stmt`, `StmtCache`, `StructScan`,
  `ExecBatch` (core has no dependency on it)
- `squill/gen` - optional code generation: `Schema` model, `ParseSchemaJSON`
  (`squill-schema/1`), `ParseDDL` (PostgreSQL subset), `ParseHarvest`
  (`squill-harvest/1`), `HarvestSQL`, `Generate` (schema constants + row
  structs), and `Run`/`Introspect` for live databases through `database/sql`
  (the caller links the driver; core and `gen` stay dependency-free)

## Dialect support matrix

Single source of truth: `featureSupport` in `features.go`. Read it with
`squill.SupportMatrix()` or render it with `squill.SupportMatrixMarkdown()`.
Levels: `native` = emitted as-is, `emulated` = deterministic rewrite, `unsupported` = `*UnsupportedError`.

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

- `ILIKE` emulation is `LOWER(col) LIKE LOWER(?)`.
- `NULLS FIRST/LAST` emulation prepends an `IS NULL` / `IS NOT NULL` sort key (MySQL).
- Oracle emulates `AS` for table aliases (omitted) and the `RECURSIVE` keyword (omitted).
- Pagination numbers are inlined as numeric literals (`uint64`, so safe); this
  also sidesteps Oracle 12.1 bind quirks in `row_limiting_clause`.
- Offset-only pagination: MySQL uses `LIMIT 18446744073709551615 OFFSET n`,
  SQLite uses `LIMIT -1 OFFSET n`, PostgreSQL/Oracle 12c use `OFFSET n` directly,
  Oracle 11g wraps with `ROWNUM`.
- `RETURNING` renders fields unqualified (`RETURNING "id"`).
- SQLite version notes: `RETURNING` needs 3.35+, `FULL`/`RIGHT JOIN` needs 3.39+.

## Executing statements and transactions (`squill/exec`)

Core stays pure `(sql, args)`. The optional `exec` package runs statements and
groups them in transactions; raw SQL commands are first-class via `RawSQL`:

```go
import (
	"github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

// One statement (builder or raw SQL):
_, err := exec.Exec(ctx, db, pg.InsertInto(users).Columns("name").Values("bob"))
_, err = exec.Exec(ctx, db, pg.RawSQL("TRUNCATE TABLE audit_log"))

// Atomic CRUD block; wraps *sql.Tx, commits on nil, rolls back on error/panic:
err = exec.WithTx(ctx, db, func(tx *exec.Tx) error {
	if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("bob")); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, pg.RawSQL("SET LOCAL statement_timeout = ?", 5000)); err != nil {
		return err
	}
	return tx.Savepoint(ctx, "s1") // plus tx.RollbackTo(ctx, "s1")
})
```

Prepared statement + struct scanning:

```go
stmt, err := exec.Prepare(ctx, db, pg.Select(ID, Name).From(Users).Where(ID.Eq(int64(7))))
defer stmt.Close()
userList, err := exec.StmtAll(ctx, stmt, exec.StructScan[User])
```

`exec.Exec`, `exec.Query`, `exec.QueryRow` accept any `squill.Statement`
(Select/Insert/Update/Delete/Union/RawSQL) and work with `*sql.DB`, `*sql.Conn`
or `*sql.Tx` through the `Runner`/`RowQuerier` interfaces. Also available:
`exec.All[T]`/`Fetch`/`QueryRowScan`, `exec.Prepare` + `Stmt` (render/prepare
once), `exec.NewStmtCache` (optional prepared-statement cache implementing
`Runner`/`RowQuerier`), `exec.StructScan[T]`/`StructAll[T]`/`StructOne[T]` (`db` tags, flattened
embedded structs, pointer/`sql.Scanner` NULL fields), and
`exec.ExecBatch`/`Tx.ExecBatch`. Executor tests use a tiny in-test fake
`database/sql/driver`, so there are no external dependencies.

Builders expose `Clone()` for template reuse (`base.Clone().Where(...)`), and
`docs/roadmap.md` records the cross-language SQL-builder survey and the
`0.2.x` → `0.8.x` handoff plan (`0.3.x` codegen, `0.4.x` pre-1.0 API hardening
+ conformance, `0.5.x` migrations, `0.6.0` SQL-first import/advisor, `0.7.0`
dialect expansion, `0.8.x` agent-facing guardrails as an idea).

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

Catalog constructs: **230/230 implemented (100%)** across PostgreSQL, MySQL,
SQLite and Oracle 12c+/11g - see the live catalog page.

`0.2.x` is closed: the core builder and `exec` are feature-complete for the
five built-in dialects, with a validated custom-dialect builder and a
capability matrix as the single source of truth.

Next (ordered, each handed off before release):

- `0.3.0`-`0.3.5` (**released**: `v0.3.0`-`v0.3.5`) - `cmd/squill-gen`:
  `squill-schema/1` JSON -> generated `schema.go` (`Table`/`Field` constants)
  with dialect type maps in `catalog/codegen/`, the PostgreSQL `-ddl` parser
  (allowlist, fail-closed diagnostics), `-rows` row structs with `db` tags for
  `exec.StructScan`, driver-free `harvest` for all five dialects, and the
  public `squill/gen` package with `-dsn` introspection (pgx/lib/pq parity).
- `0.3.6` (**released**: `v0.3.6`) - `-ddl` for MySQL, SQLite and
  Oracle 12c/11g: backticks, `AUTO_INCREMENT`/`AUTOINCREMENT`, inline keys,
  MySQL table options, `WITHOUT ROWID`/`STRICT`, Oracle `USING INDEX`/physical
  options, `USE db;` and explicit namespace rules. Oracle 26ai and 11g XE
  harvest were live-verified read-only.
- `0.3.7` (**released**: `v0.3.7`) - hardening: fuzz targets for the
  DDL/JSON/harvest parsers, DSN redaction in driver errors, `Codegen live`
  workflow for PostgreSQL/MySQL/SQLite, generated codegen section on the Pages
  site.
- `0.3.8` (**released**: `v0.3.8`) - post-audit codegen hardening:
  harvest header/literal injection fixes, Go type-expression validation, Oracle
  read-only transaction, atomic ownership-checked writes, DSN/caps/tag fixes,
  O(n²) removals and wide-catalog benchmarks. See
  [`docs/audit-0.3.7.md`](docs/audit-0.3.7.md); core/exec/site/CI findings are
  scheduled for `0.4.0`.
- `0.3.9` (**released**: `v0.3.9`) - post-audit `exec` hardening
  (non-breaking): `StructAll` resolves the column→field plan once per result set
  and reuses one destination slice (219 -> 22 allocations per 100 rows), and
  `StmtCache` prepares outside its lock, gains `NewStmtCacheLimit`/`Len`, and
  stops caching failed prepares.
- `0.3.10` (**released**: `v0.3.10`) - the remaining audit slice plus two fixes
  from real ports: `Or(...)` inside an `AND` chain now keeps its parentheses
  (it rendered `a AND b OR c`, a wider filter), `squill.Index(expr, n)` adds
  array subscripting, and the render path allocates less on paginated
  statements. CI runs the suite once per push with `-race`, gates coverage
  floors, and fuzzes nightly.
- `0.3.11` (**released**: `v0.3.11`) - the port follow-through: unqualified
  columns (`C`, `NewUnqualifiedField`), interval arithmetic with an explicit
  anchor (`SubInterval`, `pg.Ago`), `pg.AnyOf` for `= ANY($1)`,
  `pg.WasInserted`, `oracle.ToDate`, `sqlite.Ago`, `squill.Err` and the
  `*Expr` comparators; catalog back to 230/230 with 0 planned.
- `0.4.0` (**released**: `v0.4.0`) - additive pre-1.0 hardening: fail-closed
  parameter budgets per dialect (optional `paramBudget`; no signature changes),
  `Value.InChunked` + `InsertBuilder.Chunked`, and driver-free real-engine
  conformance (generated scripts run by `psql`/`mysql`/`sqlite3` in CI, no Go
  driver). The `Where(...Expr)` tightening was deferred, not scheduled. See
  [`docs/roadmap.md`](docs/roadmap.md).
- `0.4.1` (**released**: `v0.4.1`) - patch slice: `DB.Supports(f)` factory-level
  capability accessor and a missing-dialect error instead of a nil-dialect
  panic in `ToSQL`.
- `0.4.2` (**released**: `v0.4.2`) - port-feedback API additions, scoped fields
  and two hardening fixes: positional select refs (`Ordinal`), typed `Null[T]`
  literal, optional-filter helpers and bind reuse, statement-kind metadata,
  derived-table alias handles + projection-aware fields for nested queries,
  `Cast` value binding fix (§2.10) and nested `Op`/predicate grouping (§2.11).
  See [`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) §2.1-2.5,
  §2.10-2.11 and [`docs/handoff-scoped-fields.md`](docs/handoff-scoped-fields.md).
- `0.4.3` (**candidate**, in progress - dialect helper ownership, checked
  column metadata, typed DML assignments and typed output aliases landed; 2.7
  function matrix open) - typed output aliases + function matrix + typed DML
  assignments + checked column metadata (deferred from the port batch; 2.6-2.9):
  `Output[T]` aliases, per-dialect cells for core semantic helpers,
  dialect-owned helper enforcement, typed
  `Assign`/`AssignExpr`, field-based `OnConflict`/`DoUpdate`/`Excluded`, and
  optional SQL-type metadata/value-range checks for bound literals. See
  [`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) §2.6-2.9 and
  [`docs/dialect-ownership.md`](docs/dialect-ownership.md).
- `0.4.4` (**candidate**, after 0.4.3) - single-source schema/row mapping for
  JSON transports: struct-first or schema-first generation, `db`-tag
  map-row scanner for `map[string]any` rows with custom decoders
  (base64 bytea/timestamps); manual `NewField` stays supported. See
  [`docs/handoff-row-mapping.md`](docs/handoff-row-mapping.md).
- `0.4.5` (**candidate**, unscheduled, security-gated) - literal/raw SQL
  rendering `ToRawSQL() (string, error)` through an inline dialect render mode
  for text-only transports, logging/replay; fail-closed literal writer (no
  general interpolator over strings). See
  [`docs/handoff-literal-sql.md`](docs/handoff-literal-sql.md).
- `0.5.x` - migration tools: cross-dialect portability/retargeting checks and
  schema/row copy driven by squill's own AST plus the capability matrix.
- `0.6.0` - SQL-first import/advisor as an optional separate module: parse raw
  SQL/DDL into squill nodes for a documented safe subset, plus advisor reports;
  unsupported constructs fail closed, never a silent transpile.
- `0.7.0` - dialect expansion (SQL Server / MariaDB / DuckDB) through the
  custom-dialect builder.
- `0.8.x` (**idea**, unscheduled) - agent-facing authoring and guardrails:
  helper-first function catalog for editors/agents, static analyzer for
  redundant `Func` strings / `Raw` misuse / unqualified nested fields /
  dialect-tagged helpers, optional agentic/MCP query builder. See
  [`docs/roadmap.md`](docs/roadmap.md).

Run `go test ./...` from this directory.
