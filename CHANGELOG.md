# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
The core package (`squill`) and `squill/exec` live in the same Go module, so a
tag versions both (see *Versioning* at the bottom).

## [0.1.0] - 2026-12-21

First public release: a dialect-first, AST-based SQL builder with **100% of the
tracked construct catalog implemented** for PostgreSQL, MySQL, SQLite, Oracle
12c+ and Oracle 11g.

### Added — core (`squill`)

- **Dialects**: `pg`, `mysql`, `sqlite`, `oracle` (`oracle.Default` = 12c+,
  `oracle.V11`), plus `squill.New(dialect)` for custom dialects. Dialect is
  fixed at construction; `ToSQL()` takes no dialect argument.
- **SELECT**: columns/aliases, `FROM` with joins (`INNER`, `LEFT`, `RIGHT`,
  `FULL`, `CROSS`, `LATERAL`), subqueries, `DISTINCT`/`DISTINCT ON`, `WHERE`,
  `GROUP BY` (`ROLLUP`, `CUBE`, `GROUPING SETS`), `HAVING`, `ORDER BY` with
  `ASC`/`DESC` and `NULLS FIRST`/`LAST`, `LIMIT`/`OFFSET` (per-dialect
  pagination, including Oracle 11g `ROWNUM` and 12c `OFFSET/FETCH`), row
  locking (`FOR UPDATE`, `FOR SHARE`, ...).
- **CTEs**: `With`/`WithRecursive`, materialized hints, CTE-aware placeholder
  numbering.
- **Set operations**: `UNION`, `UNION ALL`, `INTERSECT`, `EXCEPT`, chaining,
  per-branch parenthesization (PG/MySQL/Oracle), `ORDER BY`/`LIMIT`/`OFFSET` on
  the combined result.
- **`VALUES` statement** (`db.Values`), native on PG/SQLite, emulated MySQL
  `VALUES ROW(...)`, unsupported on Oracle.
- **DML**: `Insert` (multi-row, `RETURNING`, identity styles), portable upsert
  (`ON CONFLICT` / `ON DUPLICATE KEY UPDATE` / Oracle `MERGE` / 11g
  `INSERT ALL`), `Update` (including `FROM` and MySQL `JOIN`),
  `Delete` (including PG `USING`).
- **DDL**: `CREATE TABLE` (column types and inline constraints),
  `CREATE INDEX`, `DROP TABLE/INDEX`, `TRUNCATE`, `ALTER TABLE`
  (`ADD`/`DROP`/`RENAME COLUMN`, multi-action where the engine allows it).
- **Expressions**: typed `Field[T]`/`Value[T]`, arithmetic and comparison
  predicates, `IN`/`NOT IN`, `BETWEEN`, `LIKE`/`ILIKE` (deterministic
  `LOWER()` emulation off-PG), null tests, boolean tests, quantified
  `ANY`/`ALL`/`SOME`, row-value comparisons, `CASE`, casts (`Cast`,
  `CastType`, `NativeType`), curated functions, aggregates with
  `DISTINCT`/`FILTER`/`ORDER BY`/`WITHIN GROUP`, window functions and frames,
  portable `StringAgg`, `Raw`/`RawValue` with `?` placeholders (`??` escapes a
  literal `?`) and `RawSQL` statements.
- **Feature matrix**: every dialect-sensitive behavior is described as data in
  `features.go` (`SupportNative` / `SupportEmulated` / `SupportNone`) and
  enforced by tests; unsupported combinations return `*UnsupportedError`
  instead of silently changing semantics.

### Added — exec (`squill/exec`)

- `Exec`, `Query`, `QueryRow` over any `Statement`.
- `WithTx`/`WithTxOptions` (isolation, read-only), automatic rollback on error,
  rollback + re-panic on panic, `Tx.Savepoint`/`Tx.RollbackTo` with validated
  savepoint names.
- `All[T]`, `Fetch`, `QueryRowScan` scan helpers and `ExecBatch`/`Tx.ExecBatch`.

### Added — tooling & docs

- Construct catalog (`catalog/constructs.json`): **156/156 implemented**
  (PostgreSQL 153/153, MySQL 141/141, SQLite 139/139, Oracle 12c+ 140/140,
  Oracle 11g 139/139) with per-dialect applicability.
- Harvested function inventories for all five dialects (`catalog/functions/`).
- Generated Pages site: landing page, catalog dashboard, coverage report
  (`cmd/site` + `internal/site`, built in CI — no generated HTML in the repo).
- `docs/reference.md` (public surface + taxonomy), `docs/security.md`
  (trust boundaries and review checklist), dialect/node playbooks, DDL
  templates, CI (gofmt, vet, catalog validation, tests) and Pages workflow.

### Known limitations at 0.1.0

Scheduled for `0.1.x` (see below): MySQL-style string-literal escaping for DDL
`Default(string)` / `StringAgg` separators only doubles `'` (these values must be
code constants — never user input); plain `string` arguments in expression
positions (`Select`, `Where`, `OrderBy`, ...) are raw SQL and bypass identifier
quoting; CI action pinning / token permissions; render hot-path allocations and
missing benchmarks.

### Versioning

- `0.1.0` — catalog-complete core + `exec` as released here.
- `0.1.x` — security and performance hardening, no intended API breakage.
- `0.2.0` — `exec` additions (prepared-statement reuse, struct scanning,
  batching guidance) and codegen (`cmd/squill-gen`), followed by `0.2.x`
  hardening. `exec` cannot be tagged independently: it is a package in the same
  module, so the module tag versions both.
