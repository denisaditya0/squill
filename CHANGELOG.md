# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and
the project uses [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
The core package (`squill`) and `squill/exec` live in the same Go module, so a
tag versions both (see *Versioning* at the bottom).

## [Unreleased]

### Added

- **`FeatureOffsetOnly` ("OFFSET without LIMIT")** - `Offset(n)` with no
  `Limit()` is now a typed capability cell instead of an invisible
  `paginate` detail: native on PostgreSQL and Oracle 12c+ (bare `OFFSET`),
  emulated on MySQL (`LIMIT 18446744073709551615 OFFSET n`), SQLite
  (`LIMIT -1 OFFSET n`) and Oracle 11g (ROWNUM subquery wrap). The render
  gate in `writePaginated` fails closed with `*UnsupportedError` when a
  dialect declares `SupportNone`, so a custom dialect's `Pagination` hook
  can no longer emit an `OFFSET` the server rejects. `Limit` + `Offset`
  together is unchanged (native everywhere). The `squill-lint` handoff
  gains the matching static rule: `Offset` without `Limit` on a statically
  known factory reports the cell's level (error for `SupportNone`,
  warning naming the rewrite for `SupportEmulated`).

## [0.6.3] - 2027-01-02

`0.6.3` is the final pillar of the SQL-first import line: `squill-lint`, the static analyzer with the full rule set from `handoff-lint.md`. Pure enforcement/authoring layer — core render behavior is unchanged; no new query API; zero third-party deps in the main module.

### Added

- **`cmd/squill-lint`** - CLI tool performing static analysis on squill SQL:
  1. **Scope/ambiguity** — `NewUnqualifiedField` used with JOINs/multiple sources/nested derived tables; duplicate output names in projections without `As` aliases
  2. **Redundant / risky escape hatches** — `Func("coalesce"/"lower"/...)` for names with core semantic helpers; dialect-owned helpers via `Func`/`Op`/`Raw` without `own(...)`; semantic helpers with `SupportNone` cells (e.g. `Least`/`DateTrunc` on MySQL/SQLite/Oracle); `Cast`/`Op` with boolean predicates; `Raw`/`RawSQL` non-constant text; `IN` over `InChunked` list budget
  3. **Typed DML / API alternatives** — `Set(f.Name(), v)` / `Assign(f.Name(), v)` where typed `f.Assign(v)` / `AssignExpr` exists; `strings.HasPrefix("SELECT")` where `StatementKindOf` is available; builder mutation/clone without `Clone()`
  4. **Schema/tag consistency** (optional) — `NewField` column names/types vs generated DDL snapshot; `db:"..."` tags unique and present on row structs; map-row key literals matching columns

- **`sqimport` integration** — linter rules consume the same capability manifest (`features.go` + `func_matrix.go`) used by `sqimport.Advise`, so findings are deterministic and driven by the same support-level cells; no silent transpilation.

### Diff

- [`v0.6.2...v0.6.3`](https://github.com/denisaditya0/squill/compare/v0.6.2...v0.6.3) (this release).

---

## [0.6.2] - 2027-01-02

### Added

- **`sqimport.Advise`** - parse + import + capability-manifest check: positioned parse errors, feature-cell findings (unsupported fails closed, emulated reported), `CheckPortability` classifications.
- **`sqimport.AdviseAll` / `sqimport.Summary`** - script-level advisories and a deterministic text report; findings never include bound values or raw SQL bodies.

## [0.6.1] - 2027-01-01

`0.6.1` is the second pillar of the SQL-first import line: the AST-to-builder converter (`sqimport.Import`) turns a parsed statement into a `squill` builder, plus a Go-source emitter (`sqimport.Emit`). Additive; no squill API breakage; core rendering untouched.

### Added

- **`sqimport.Import`** - SELECT/INSERT/UPDATE/DELETE/VALUES conversion with projections, FROM, JOINs, WHERE, GROUP BY, HAVING, ORDER BY, LIMIT/OFFSET, locking, WITH/CTE, RETURNING, ON CONFLICT/DUPLICATE KEY, INSERT IGNORE/OR REPLACE; expressions map onto typed squill helpers.
- **`sqimport.Emit`** - renders a parsed statement as gofmt-clean, deterministic Go source rebuilding it with squill builders.
- **`sqimport.SQLDialect`** - PostgreSQL/MySQL/SQLite/Oracle12/Oracle11 selectors binding to the matching factory.

## [0.6.0] - 2027-01-01

`0.6.0` is the first pillar of the SQL-first import line: a statement-level SQL parser in `squill/schema` (`ParseSQL` → typed AST, positioned fail-closed diagnostics). See [`docs/release-notes/v0.6.0.md`](docs/release-notes/v0.6.0.md).

### Added

- **`schema.ParseSQL`** - statement-level parser for the safe subset (SELECT, INSERT, UPDATE, DELETE, VALUES, WITH/CTE) returning a typed AST (`SelectStmt`/`InsertStmt`/`UpdateStmt`/`DeleteStmt`/`ValuesStmt` with a Pratt-style expression tree); anything outside the subset fails closed with a `line:col` diagnostic.
- **`schema.lexSQL`** - statement tokenizer with positions, `$n`/`?` bind-parameter tokens, doubled-quote escapes only, comment skipping.

## [0.5.4] - 2026-12-29

`0.5.4` is the coverage-recovery and logic-fix slice: CI floors restored with real tests, and `schema.Diff`/`squill-migrate` bugs fixed. See [`docs/release-notes/v0.5.4.md`](docs/release-notes/v0.5.4.md).

### Fixed

- **`schema.ParseDDL` captured the statement terminator** - `captureType`/`captureExpr` now stop at the first top-level `;`, so types and DEFAULT expressions are captured verbatim up to statement end.
- **`schema.Diff` logic errors** - missing-namespace panic, phantom changes on namespace reorder, cross-namespace table matching, and `RenameColumn` emission.
- **Constraint diffing** - PK/UNIQUE/FK/CHECK matched by shape, not name, emitting `AddConstraint`/`DropConstraint` with `Change.ConstraintType`; `schema.Table.Checks` captured.
- **`ALTER TABLE ... RENAME TO` index sync** - subsequent ALTERs on the new name no longer fail.
- **`squill-migrate` manifest corruption** - `CreateMigrationManifest` fails on a corrupt manifest instead of silently resetting `applied`.
- **Oracle parser dead code** - restored the `ORGANIZATION EXTERNAL` error path.

### Internal

- Coverage floors restored with real tests: `schema` 65, `exec` 85, `cmd/squill-migrate` 65; module total 85.8%. Audit in [`docs/audit-0.5.4.md`](docs/audit-0.5.4.md).

## [0.5.3] - 2026-12-28

`0.5.3` is the migration-completion slice: schema diffing, migration safety checks, management hooks, Oracle schema story, and the shared parser/codegen foundation for the `0.6.0` SQL-first import. See [`docs/release-notes/v0.5.3.md`](docs/release-notes/v0.5.3.md).

### Added

- **Schema diffing (`-from`/`-to`)** - `schema.Diff()` returns typed changes; `-allow-risky` gate; report with dependency graph and risky operations.
- **Management hooks** - `GetMigrationHistory`, `MarkMigrationApplied`, real `CheckMigrations` validation (duplicates, type compatibility, dependency ordering, NOT NULL guards).
- **Parser: CHECK and index capture** - `schema.Table` model extended; parse → render → parse round-trips deterministic per dialect.
- **Codegen: enriched emission** - constraints, indexes, CHECKs as generated constants; regeneration byte-identical.
- **Oracle schema story** - schemas are users; `CreateSchema`/`DropSchema` stay fail-closed; documented.
- **SQL runner gaps** - `PrepareTx`, `WithConnTx`, `WithSavepoint`/`Release`; nested-tx-via-savepoint documented.

## [0.5.2] - 2026-12-28

`0.5.2` is the schema migration diffing slice: `squill-migrate` gains `-from`/`-to` schema diffing, real migration safety checks, parser ALTER breadth, and `squill/exec` runner gaps are closed. Additive; no squill API changes; core rendering untouched. See [`docs/release-notes/v0.5.2.md`](docs/release-notes/v0.5.2.md).

### Added

- **Schema diffing (`-from` / `-to`)** - `squill/schema.Schema.Diff(other Schema) ([]Change, error)` computes typed changes between two schemas.
- **Migration safety checks** - `CheckMigrations` is now a real validation pass: duplicate names/versions, per-dialect type-compatibility matrix, dependency ordering, NOT NULL-on-populated-column guards.
- **`-allow-risky` gate** - risky changes are reported and never applied silently unless `-allow-risky` is explicitly passed.
- **Parser ALTER breadth** - `parseAlter()` now supports `DROP COLUMN`, `ALTER COLUMN ... TYPE`, `SET/DROP DEFAULT`, `SET/DROP NOT NULL`, `RENAME COLUMN ... TO ...`, and `RENAME TO ...`.
- **SQL runner prepared statements for `*sql.Tx`** - new `TxPreparer` interface and `PrepareTx()` function.
- **Connection-scoped transactions** - `WithConnTx()` helper for `*sql.Conn`.
- **Savepoint helpers** - `WithSavepoint()` and `Release()` methods on `*Tx`.

### Internal

- **Schema diff tests** - `schema/schema_test.go` covers every change kind and per-dialect type mapping.
- **Parser ALTER tests** - `gen/ddl_test.go` updated for new ALTER operations.
- **SQL runner tests** - `exec/prepare_scan_test.go` and `exec/exec_test.go` cover `PrepareTx`, `WithConnTx`, `WithSavepoint`, `Release`.
- **Diff** - [`v0.5.1...v0.5.2`](https://github.com/denisaditya0/squill/compare/v0.5.1...v0.5.2) (2 commits).

## [0.5.1] - 2026-12-27

`0.5.1` is the schema migration tooling slice: cross-dialect migration CLI,
schema parsing and type mapping. Additive; no squill API changes; codegen
behavior unchanged. See [`docs/release-notes/v0.5.1.md`](docs/release-notes/v0.5.1.md).

### Added

- **Schema migration CLI** (`squill-migrate`) - cross-dialect schema migration
  CLI (`-input`, `-ddl`, `-source`, `-target`, `-output`, `-dry-run`, `-validate`)
  that reads DDL/JSON/harvest schema input and generates target-dialect up/down
  migration SQL, a `migrations.json` manifest and a migration report.
- **Migration generation** - automatic type mapping through core `squill.Dialect`
  rendering, per-table up/down scripts, validation (duplicate names/versions)
  and organized per-engine output directories.
- **Shared `squill/schema` parser** - DDL/schema/harvest parsing moved from
  `gen` into `squill/schema` so codegen and migration tooling use the same
  parser; `gen` keeps backward-compatible aliases.

### Internal

- Migration tool tests cover DDL/JSON/TSV input, generation, validation,
  manifest/report output and multi-dialect rendering; parser fuzz tests
  remain in the shared schema package.
- Docs updated for `squill-migrate` usage and input/output formats.

## [0.4.6] - 2026-12-25

`0.4.6` is an additive post-`0.4.5` patch: custom-dialect authoring hooks/fail-closed validation plus docs/site decision-flow and coverage-summary polish. See [`docs/release-notes/v0.4.6.md`](docs/release-notes/v0.4.6.md).

### Added

- **Dialect-builder hooks** - `PaginationTies`, `Name`, `ParamBudgets`,
  `RegexTilde`/`RegexFunc`, `NullSafeEq`, `DropIndexOnTable` and
  `LiteralBackslashUnsafe` on `NewDialect`/`DeriveDialect`; native
  `FeatureFetchWithTies` requires `PaginationTies` and native
  `FeatureRegexMatch` requires a regex style at `Build`.
- **DeriveDialect rename** - `Name` renames a derived dialect for errors and
  diagnostics without changing its built-in family or owned-helper identity.

### Changed

- **DeriveDialect positioning** - documented as a general override builder that
  inherits every base hook, not a Functions-only tool; custom `NewDialect`
  dialects remain fail-closed on `ToRawSQL`, while derived dialects inherit the
  base's verified literal writer.
- **Fail-closed cell/data validation** - `SupportNone` is authoritative for
  `FeatureILike`, `FeatureNullsOrdering` and `FeatureIsDistinctFrom/True/Unknown`
  (no emulation/NULL-safe path when a cell is `None`); blank-name builders no
  longer panic on chained setter calls; `Build` returns an independent dialect copy.
- **Docs/site** - added Mermaid decision flows (function/expression choice, feature
  support, new dialect) to docs and generated catalog/functions pages; catalog
  coverage shows summary percentages (no statement line fractions) and templates use
  sharp corners.

## [0.4.5] - 2026-12-24

`0.4.5` is the dialect-extension slice: derived dialects, user-supplied
function cells, `SemanticFunc[T]` and factory-mixing errors. Additive;
`Statement`, `Dialect` and `ToSQL` are unchanged and no global registry is
added. See [`docs/release-notes/v0.4.5.md`](docs/release-notes/v0.4.5.md).

### Added

- **Derived dialects** - `DeriveDialect(base).Functions(...).Build()` copies a
  built-in or `NewDialect` dialect's quoting, placeholders, pagination,
  features, types and built-in function cells into a new instance without
  mutating the base. User maps are validated and copied; re-derivation is
  rejected (declare all cells in one map); two derived instances never share
  added cells.
- **User-supplied function cells** - `NewDialect` and `DeriveDialect`
  `.Functions(...)` now accept user-defined `Function` ids in addition to core
  ids. `SupportNative` requires a validated SQL-identifier `Name` rendered via
  the render context; `SupportNone` may carry `Reason`/`Alternate`;
  `SupportEmulated` is rejected. Dialect-only and grammar-bound core ids keep
  their built-in-only rules. User ids stay out of `AllFunctions` and
  `FunctionMatrix()`. Resolution for a derived dialect checks its own map,
  then inherited base cells, then the fallback.
- **`SemanticFunc[T](fn, args...)`** - exported constructor for calls resolved
  through the function matrix, so a user package can wrap a typed helper for a
  user-defined id. `Expr` arguments render as expressions and other values stay
  bound; missing cells fail closed with `*UnsupportedFunctionError` and no
  partial SQL.
- **Factory-mixing errors** - a statement builder (or CTE/UNION/derived query)
  nested inside another statement must have the same exact dialect identity as
  the render dialect. Mixing `pg.Default` with a derived instance, or two
  derived instances, fails at `ToSQL()`/`ToRawSQL()` with
  `*DialectMismatchError{Helper: "nested statement"}` naming origin and render
  dialects, before any SQL is returned. Two `*DB` values sharing one dialect
  value still work.

### Changed

- **Ownership for derived dialects** - a derived dialect keeps its base's
  built-in family so existing `pg.*`/`mysql.*`/`sqlite.*`/`oracle.*` helpers
  render unchanged, but it gets its own instance identity for user-owned
  helpers: `Owned(ext, ...)` matches only that instance, while
  `Owned(pg.Default.Dialect(), ...)` matches the base and derived PostgreSQL
  instances. Nested-statement composition requires exact identity, not family.

### Security

- Function cells remain data-only: user-supplied ids and native names are
  validated SQL identifiers and never become raw SQL fragments; values stay
  bound. Errors name the function id/type and dialect, never bound values.
- Derived/user cells are per-instance and fail closed on unextended dialects;
  mixed-factory nested statements return no partial SQL and `Raw` text stays
  opaque/caller-owned.

### Internal

- `dialect.go` (`derivedFrom`), `custom.go` (`DeriveDialect`, validation,
  copying), `func_matrix.go` (`resolveFunctionCell` derived order,
  `SemanticFunc`), `owned.go` (derived family vs instance ownership),
  `context.go` (`checkStatementOrigin`) and statement-builder `writeSQL` entry
  points (origin check). Tests in `dialect_extension_test.go` plus updated
  function-matrix/custom tests.

## [0.4.4] - 2026-12-23

`0.4.4` is the literal/raw SQL rendering slice: `stmt.ToRawSQL()` inlines bound
values as dialect literals for text-only transports, logging, replay and
tooling. Additive; `ToSQL`, `Statement` and `Dialect` interfaces are unchanged
and custom/external statements fail closed. See
[`docs/release-notes/v0.4.4.md`](docs/release-notes/v0.4.4.md).

### Added

- **Literal SQL rendering** - `stmt.ToRawSQL()` on every built-in builder and
  `rawStatement`, optional `RawSQLer` interface and `squill.ToRawSQL(stmt)`
  helper. A dialect-bound literal writer handles `nil`, bool (`FeatureBoolLiteral`
  native PG/MySQL/SQLite, Oracle fails closed), integers, floats, strings
  (dialect-safe quotes/backslash rules, NUL rejected), and `[]byte` hex
  literals; unsupported value kinds fail closed with position/type errors and
  no SQL. Shared binds inline at every occurrence, nested queries inherit
  literal mode, bind budgets are skipped, and `NewDialect`/external dialects
  fail closed. Conformance covers `optional_eq_raw`, `param_raw` and
  `literal_values_raw` on PostgreSQL 16, MySQL 8.4 and SQLite.

## [0.4.3] - 2026-12-23

`0.4.3` is the additive pre-1.0 surface-and-guardrail slice: typed output
aliases, a per-dialect function matrix with semantic helpers, typed DML
assignments, checked column metadata and dialect-helper ownership enforcement.
No `Statement` signature changes; fail-closed changes cover wrong-factory
dialect helpers, `Index` operand binding and the hardening items below. See
[`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) and
[`docs/dialect-ownership.md`](docs/dialect-ownership.md).

### Added

- **Function matrix** - `FunctionSupport(d, fn)`, `FunctionMatrix()`,
  `FunctionMatrixMarkdown()`, `AllFunctions` and `FunctionCell` expose how each
  dialect renders core semantic functions (`native`, `emulated`, `unsupported`
  with gap `Reason`/`Alternate`). Existing scalar helpers (`Lower`, `Upper`,
  `Length`, `Substr`, `Coalesce`, `NullIf`, `Round`, `Abs`) render
  byte-identically through the matrix. `NewDialect(...).Functions(...)` adds
  data-only custom cells (`SupportNative` + valid `Name`, or `SupportNone`;
  `SupportEmulated` is built-in only), and unsupported cells fail closed with
  `*UnsupportedFunctionError`. Aggregate rows (`count`/`sum`/`avg`/`min`/`max`)
  are introspection-only.
- **Semantic function helpers** - `Least[T](vals ...Value[T])` (ignore-NULL,
  at least two values) and `DateTrunc(unit DateUnit, v Value[time.Time])`
  (`DateYear` ... `DateSecond`, PostgreSQL `date_trunc` semantics). PostgreSQL
  is native; MySQL/Oracle `LEAST`, SQLite scalar `MIN` and MySQL/SQLite/Oracle
  `date_trunc` differ or are missing, so those cells are `SupportNone` with gap
  entries (Oracle `TRUNC` returns DATE and uses format models, not
  conformance-verified) instead of silently changing behavior. Conformance
  cases pin PostgreSQL NULL/unit semantics and fail-closed cells.
- **Dialect-only function helpers** - `pg.ToChar`, `oracle.ToChar` (the Oracle
  format model uses the `ValidDateFormat` allowlist and is inlined; PostgreSQL
  binds the pattern), `pg.JSONBArrayElementsText`, `pg.Concat` (PostgreSQL
  ignore-NULL semantics, one value required) and `pg.GenRandomUUID`
  (`CAST(gen_random_uuid() AS text)`). Each is wrapped in `Owned(...)` and fails
  with `*DialectMismatchError` through another factory; the function matrix
  carries owner-only rows (`to_char`, `jsonb_array_elements_text`, `concat`,
  `gen_random_uuid`) with gap entries for the dialects that lack them.
  `docs/dialect-ownership.md` inventory is now 47 helpers.
- **Typed output aliases** - `AsOutput[T](expr, alias)` returns
  `Output[T]`, a typed handle embedding `Value[T]` as an identifier reference
  to the select-list alias (for outer `Where`/`OrderBy` references on a
  single-source derived read, replacing `NewUnqualifiedField`, and same-SELECT
  `ORDER BY`). `Projection()` renders `expr AS "alias"`; `Alias()`/`Name()`
  return the alias. The handle never expands to the expression (it is always the
  quoted alias), never changes `GROUP BY` resolution, and fails closed for an
  empty alias or zero value. Documented caveats: `GROUP BY` prefers an input
  column on PostgreSQL, `WHERE`/`HAVING` cannot rely on a select alias on
  servers that reject it, and multiple sources make the unqualified reference
  ambiguous.
- **Typed DML assignments** - field-built `Assignment` descriptors:
  `f.Assign(v)` (bound, T-checked, checked-domain validated),
  `f.AssignExpr(expr)`, `f.ExcludedAssign()` and `ExcludedField(f)`. New
  consumers: `Update.Assign(...)` beside `Set`, `Insert.Row(...)` (derives and
  validates the column list, fails closed on order/length mismatch),
  `OnConflictFields(...)` and `DoUpdateFields(...)`. Column names come from the
  fields; single-table UPDATE/upserts render identically to the string API,
  MySQL `UPDATE ... JOIN` qualifies from the field's table/alias (PostgreSQL
  `UPDATE ... FROM` stays unqualified), and zero/derived fields fail closed at
  `ToSQL`.
- **Checked columns** - `NewFieldChecked[T](table, name, SQLType)` attaches the
  column's SQL value domain to a typed field: `SQLInt2`/`SQLInt4`/`SQLInt8`, the
  unsigned `SQLUint8`/`16`/`24`/`32`/`64`, and text domains `SQLVarchar(n)` /
  `SQLChar(n)`. The typed paths that bind a value against the field (`Eq`, `Ne`,
  `Gt`, `Gte`, `Lt`, `Lte`, `In`, `NotIn`, `InChunked`, `Between`, `NotBetween`,
  `IsDistinctFrom`, `IsNotDistinctFrom`) validate at `ToSQL` and fail closed with
  the column and SQL type (the bound value is never echoed, e.g. `column "retry"
  (int4): value out of range for int4`); non-integer/non-text values and invalid `SQLType`
  values fail too. The Go type may be wider than the column; fields without
  metadata behave exactly as before. `numeric(p,s)` is not modelled yet.

### Changed

- **Dialect helpers fail closed on the wrong factory** - every helper in `pg`,
  `mysql`, `sqlite` and `oracle` now carries its owning dialect family. Rendering
  it through another dialect's factory returns `*squill.DialectMismatchError`
  (naming the helper, owner and render dialect) with empty SQL/args instead of
  emitting foreign SQL - e.g. `pg.Now` in a MySQL statement, or `oracle.ToDate`
  rendered for PostgreSQL, where a same-named `to_date` would otherwise resolve
  with different semantics. `oracle` helpers work through both Oracle 12c and
  11g; a `NewDialect` dialect never matches a built-in helper; owner-factory
  SQL/args are byte-identical. See `docs/dialect-ownership.md`.

### Fixed

- **`SubqueryAs` / `CTE.Field` with string projections** - a raw select item
  that is a plain identifier (`Select("a", "b")`, optionally table-qualified or
  double-quoted) or `expr AS alias` is now recognised as an output name, so the
  scoped handle validates against `a, b`. When no projection has a determinable
  name (e.g. an unaliased `count(*)`), the handle stays unchecked instead of
  failing with a misleading `available: none`.
- **Empty optional filters** - `OptionalEq` and `OptionalILikePrefix` with an
  empty value/prefix render `1 = 1` with no bind (all rows, including Oracle
  where `''` is NULL); non-empty values stay bound and the ILIKE pattern is
  escaped once at construction.
- **`StatementKindOf` edge classifications** - `SELECT ... INTO` reports
  `KindDDL`, row-locking selects and typed-nil builders report `KindUnknown`,
  and DML builders promote a non-read CTE body.
- **`GroupBy(Ordinal(n))` gating** - ordinal wrappers stay behind
  `FeatureGroupByOrdinal`, so Oracle returns `*UnsupportedError` on every path.
- **`Clone` / `InsertBuilder.Chunked` isolation** - `Clone` deep-clones CTE
  definitions and chunks own their rows and cloned clauses.
- **Pagination sub-contexts** - inherit `unqualified`/`upsertTarget`/shared-bind
  state; placeholder-reuse probing is cached per render; DDL foreign-key
  references reject bound parameters through `writeDDLExpr`.

### Security

- **`Index` binds non-`Expr` operands** - a plain string or other non-`Expr`
  passed to `Index(x, n)` is now a bound parameter instead of raw SQL (matching
  `Cast`); pass `Raw`/`Expr` for SQL.
- **External dialect literal fallback** - an external `Dialect` without the
  built-in literal writer doubles quotes and fails closed on NUL and backslash.

### Internal

- `owned.go` (`Owned`, `DialectMismatchError`), a per-package `owned.go`, all 47
  dialect helpers wrapped (pg 26, mysql 8, sqlite 6, oracle 7),
  `ownership_test.go` tables (each helper x five built-ins) and `owned_test.go`
  (family, custom-dialect and invalid-argument cases).
- Function matrix (`func_matrix.go`, `func_semantic.go`): complete-matrix,
  behavior, custom `.Functions`, fallback and `docs/reference.md` table-sync
  tests; conformance grew to 13 cases (`least_nulls`, `date_trunc`) with updated
  expected markers for PostgreSQL 16, MySQL 8.4 and SQLite (run in the
  Conformance workflow); coverage floors pass (module 87.7%).

## [0.4.2] - 2026-12-23

`0.4.2` is the additive feature-and-hardening slice: port-feedback additions plus
scoped fields for nested queries. Additive except two fail-closed hardening fixes
(`Cast`, `Op`); no `Statement` signature changes. See
[`docs/handoff-port-feedback.md`](docs/handoff-port-feedback.md) and
[`docs/handoff-scoped-fields.md`](docs/handoff-scoped-fields.md).

### Added

- `squill.Ordinal(n)` - a 1-based select-list position for `GROUP BY` /
  `ORDER BY`: `GroupBy(Ordinal(1))` renders `GROUP BY 1`, `OrderBy(Desc(Ordinal(2)))`
  renders `ORDER BY 2 DESC`. It renders the validated integer, never SQL text or
  a bind, and `n < 1` fails at `ToSQL`. `GROUP BY` positions are not portable
  (Oracle reads a numeric literal as a constant), so that use is the new
  `FeatureGroupByOrdinal` cell: native on PostgreSQL/MySQL/SQLite, `SupportNone`
  on Oracle 12c/11g where it returns `*UnsupportedError`. `ORDER BY` positions
  work on all five.
- `squill.Null[T]()` and `Case[T].ElseNull()` - a typed `NULL` **literal** with
  no bound argument: `NewCase[float64](nil).When(cond, secs).ElseNull()` renders
  `ELSE NULL END` and does not grow `ToSQL`'s argument count, unlike
  `Else(nil)`/`Val[T](nil)`, which bind a NULL parameter. Use it where a bind is
  rejected or an extra parameter is unwanted.
- `squill.StatementKindOf(stmt)` - classifies a built statement for read/write
  routing without parsing SQL text: `KindSelect`, `KindInsert`, `KindUpdate`,
  `KindDelete`, `KindDDL`, `KindUnknown` (`ReadOnly` is true only for select). A
  `WITH` prefix cannot hide a write: a data-modifying or unclassifiable CTE
  promotes the whole statement, and `RawSQL`/external statements are
  `KindUnknown` so a transport treats them conservatively.
- `squill.Param[T](v)` - one value used at several positions. Numbered
  placeholders (PostgreSQL, Oracle) bind it once and reuse `$n`/`:n`; `?`
  dialects bind again so the SQL stays correct. State is per render and keyed by
  the node, so renders are independent and a shared `Param` is safe under
  `-race`.
- `squill.OptionalEq(col, v)` / `squill.OptionalILikePrefix(col, prefix)` - the
  "empty filter value means all rows" predicate: `($n = '' OR "col" = $n)` with
  one bind on numbered dialects (two on `?` dialects), and a literal
  case-insensitive prefix that carries `ESCAPE '\'` and needs no concat
  operator. NULL semantics are pinned by conformance: the empty branch includes
  a NULL column, a real value excludes it. The suite gained `optional_eq`,
  `optional_ilike_prefix` and `optional_null_semantics`, verified on PostgreSQL
  16, MySQL 8.4 and SQLite.
- **Scoped derived tables and CTE fields** - `SubqueryAs(q, alias)` returns a
  `*DerivedTable` handle usable in `FROM`/`JOIN` and as the source of
  alias-qualified fields (`d.Field[T]("col")` → `"d"."col"`), so a join or a
  second derived table can no longer make a projected column ambiguous
  (`Subquery` still returns an `Expr`). When the subquery is a Select/Union
  builder, `Field` validates the output name against its projection (including
  `As` aliases) and fails closed at `ToSQL` with the available names; an opaque
  query is unchecked, and `T` stays the caller's declaration. `CTE.Field[T]`
  gives the same handle for a CTE, honouring `Columns(...)` when declared.
  Unqualified rendering keeps its lenient default (no strict mode); the
  conformance suite gained `derived_join` (two derived tables with the same
  column names joined through handles).

### Changed

- **`Cast` / `CastType` bind non-`Expr` input** - a plain Go value, including a
  string, is now a bound parameter (`CAST($1 AS timestamp)`) instead of raw SQL,
  so `Cast[T](requestString, ...)` can no longer reach the SQL text. Pass
  `Raw(...)` (or another `Expr`) when SQL is intended. Unlike the `...any`
  expression positions, where a string still means raw SQL.

### Fixed

- **`Op` parenthesises compound operands** - a comparison, `IN`, `LIKE`, `AND`/
  `OR`, `NOT`, `IS NULL` or `IS DISTINCT FROM` operand renders as
  `(("a" = $1) = $2)` instead of the chained `("a" = $1 = $2)`; atomic operands,
  arithmetic and nested `Op` render byte-identically.

## [0.4.1] - 2026-12-23

`0.4.1` is the patch slice of items that did not need a minor: a factory-level
capability query and a panic-free `ToSQL` for a builder that was never attached
to a DB. Additive; no breaking change. (The stale README code fence listed with
them was already fixed in `0.2.x`.)

### Added

- `DB.Supports(f Feature) bool` - the factory-level form of `Dialect.Supports`,
  for handlers that hold the `*DB` but not the dialect. Emulated features return
  false, exactly as on `Dialect`; `DB.Dialect().Support(f)` keeps the
  native/emulated/unsupported distinction.

### Fixed

- **A zero-value builder's `ToSQL` returns an error instead of panicking** -
  every `ToSQL` now renders through `renderWith`, which reports a builder with no
  DB (`squill: builder has no dialect; construct builders from a DB ...`).
  Previously `var b squill.SelectBuilder; b.ToSQL()` dereferenced a nil `*DB`.

### Internal

- `zero_value_test.go`: all 19 DB-backed builders return the missing-dialect
  error with empty SQL/args, and `DB.Supports` agrees with `Dialect().Supports`
  across every feature and factory.

## [0.4.0] - 2026-12-23

`0.4.0` is the additive pre-1.0 hardening slice: parameter budgets, chunking and
driver-free real-engine conformance. No signature changes. See
[`docs/handoff-0.4.0.md`](docs/handoff-0.4.0.md),
[`docs/roadmap.md`](docs/roadmap.md) and
[`docs/audit-0.3.7.md`](docs/audit-0.3.7.md).

### Added

- **Parameter budgets** - every built-in dialect now declares the server's hard
  limits through an optional `paramBudget` interface (external `Dialect`
  implementations keep compiling and are treated as uncapped): PostgreSQL and
  MySQL 65,535 bound parameters, SQLite 32,766, Oracle 65,535 plus 1,000
  expressions per `IN` list. `ToSQL` rejects an over-budget statement with the
  limit, the count and the remedy, instead of letting the server fail after a
  successful build. It fails closed - no statement is split or rewritten
  silently.
- `Value.InChunked(vals...)` - `IN` split at the dialect's list budget and ORed:
  2,500 values render as three lists on Oracle and one everywhere else. It
  refuses more than eight lists, because a single Oracle statement is capped at
  64 KB of SQL text.
- `InsertBuilder.Chunked(rowsPerChunk)` - a multi-row INSERT split into
  `[]Statement` that fit the bind budget and share the column list;
  `rowsPerChunk <= 0` derives the size from the budget and fails closed on a
  dialect that declares none. `RETURNING`, `WITH`, `FromSelect` and
  `DefaultValues` are refused: their meaning does not survive the split.
- `exec.ExecBatch` documents that it executes rendered statements and never
  splits one to fit a budget.

### Internal

- `budget_test.go` pins the limits per dialect, `InChunked` ordering and the
  eight-list ceiling, and `Chunked` split/refusal semantics; `docs/security.md`
  §9 records the fail-closed rule.
- **Real-engine conformance is driver-free.** `internal/conformance` renders
  self-checking scripts and `cmd/conformance` writes them; the new Conformance
  workflow runs them with each engine's own client (`psql`, `mysql`, `sqlite3`)
  and diffs the printed `ok:<case>` markers against the committed
  `testdata/conformance/*.expected`. Seven cases cover `LIKE ... ESCAPE`,
  `ILIKE` (native vs `LOWER() LIKE LOWER()`), `NULLS LAST` in both directions,
  offset-only pagination, tuple `IN` and upsert merging, and all seven pass on
  PostgreSQL 16, MySQL 8.4 and SQLite. No driver is linked, so `go.mod` still
  has no requirements; `internal/conformance` joins the coverage floors.
## [0.3.11] - 2026-12-22

Follow-through from two real ports: every statement those services hand-wrote
renders from a node, the catalog is back to 100%, and the helper gaps a port hit
are closed. No breaking change; `0.4.0` stays additive.

### Added

- `squill.C` / `NewUnqualifiedField[T]` - unqualified, dialect-quoted columns for
  single-table statements.
- `squill.Index(expr, n)` - array subscripting, `(array_agg(x ORDER BY y))[1]`.
- `SubInterval(anchor, n, unit)` + `pg.ClockTimestamp`/`StatementTimestamp`/
  `LocalTimestamp`; `pg.Ago`/`oracle.Ago`/`mysql.Ago` are the `now()`-anchored
  shorthand. `now()` is the transaction start, so a reclaim loop can now say
  which clock it means.
- `pg.AnyOf(col, vals)` - `("col" = ANY($1))` with one array bind; closes the last
  planned catalog row. PostgreSQL only; the driver must encode the slice.
- `pg.WasInserted()` - `(xmax = 0)` for `RETURNING`, one upsert reports
  insert-vs-update.
- `oracle.ToDate(v, format)` - `TO_DATE(:1, 'YYYY-MM-DD')`, model inlined through
  an allowlist and failing closed otherwise.
- `sqlite.Ago(n, unit)` - `datetime('now', '-35 minutes')`; unknown units fail
  closed because SQLite ignores unrecognised modifiers silently.
- `squill.Err(err)` - an expression whose render fails with a fixed error.
- `.NeExpr`, `.GtExpr`, `.GteExpr`, `.LtExpr`, `.LteExpr` - compare a column with
  an expression without dropping to `Op`.

### Changed

- The statement corpus is local-only: `testdata/sql/corpus/` is gitignored (it
  held application SQL), `docs/sql-corpus.md` keeps the construct list and a new
  *Binding: literal vs bound* section, and the verdict vocabulary
  (`typed`/`weird`/`fragment`/`raw`) is enforced by a test.
- Catalog: 230/230 implemented, 0 planned.

### Internal

- `cmd/sqlcorpus` + `internal/sqlcorpus` (internal, never shipped): harvests the
  PostgreSQL, SQLite and MySQL regression suites into a gitignored local corpus
  plus `gap-report.md` (constructs the engines exercise, ranked) and
  `reference.md` (one engine-tested statement per construct). Nothing it
  produces is committed: MySQL's suite is GPL-2.0, the rest is regenerable.

## [0.3.10] - 2026-12-22

Remaining post-audit slice plus two fixes from real port evaluations: a silent
`OR`-grouping bug that widened filters, and array subscripting. No breaking
change; `0.4.0` stays additive.

### Performance

- Render hot path (no API change): a dialect resolves its capability row once, so
  every `Support`/`Supports` check is a single lookup instead of two;
  identifier quoting scans for the quote character (`strings.IndexByte`) instead
  of copying byte by byte; `writePaginated` numbers nested placeholders from a
  base offset instead of allocating and copying a prefix argument slice; INSERT
  reserves placeholder capacity from the row shape instead of counting every
  value first. Paginated renders 14 -> 12 allocations, unions 17 -> 15, wide
  aliased joins 18 -> 16; single-statement renders are unchanged.
- `internal/catalog` counts harvested function/type entries without
  materializing one `json.RawMessage` per entry; `internal/site` resolves a
  coverage file's package once per file instead of once per line.
- `bench_test.go` gains `Clone`, deep `And`/`Or` nesting, and CTE + named-window
  benchmarks.

### Added

- `squill.Index(expr, n)` - array subscripting, 1-based:
  `(array_agg(x ORDER BY y))[1]`. Reported by a real port that had to hand-write
  it. Subscript below 1 fails closed.
- Coverage floors (`coverage_floor_test.go`), enforced by `TestCoverageFloors`
  when a `coverage.out` profile is present and wired into CI: overall and
  `squill`/`exec`/`gen`/`internal/catalog`/`internal/site`/`cmd/squill-gen`
  at 85%, `cmd/catalog` at 90%. Overall is 86.0%.
- `docs/migrating-from-go-sqlbuilder.md`: what maps to what, the two behaviours
  to adapt to (duplicate binds for a reused placeholder, inlined
  `LIMIT`/`OFFSET`), and the verdicts on gaps that real ports reported.

### Fixed

- **`Or(...)` passed as one item of a condition list lost its parentheses** -
  `Where(a, Or(b, c))` rendered `a AND b OR c`, which SQL parses as
  `(a AND b) OR c`: a **broader** filter than written, so the query returned
  rows it should have excluded. Every `AND`-chained site is now covered
  (SELECT `WHERE`/`HAVING`, UPDATE/DELETE `WHERE`, the upsert update predicate
  and partial-index predicates). `Or` groups nested inside `And` were already
  correct, and a lone `Or` group still renders without redundant parentheses.

### Internal

- `cmd/catalog` tests: `execute` (exit codes, `-h`, bad flag) plus snapshot
  error paths and the unharvested/undefined report — 67.6% -> 97.6%.
- `gen` tests for `WriteFiles` target validation, hand-written `rows.go`
  preservation, `ValidateDSN`, DSN file resolution, and DDL variants
  (referential actions, MySQL table options, Oracle `USING INDEX`, SQLite
  `WITHOUT ROWID`/`STRICT`, fail-closed messages) — 84.8% -> 85.4%.
- CI runs the suite **once** per push: Pages builds from the coverage artifact
  through `workflow_run` instead of re-running the tests, and `pages: write`
  now exists only in the deploy job. Unit CI runs `-race` with coverage in one
  pass, caches the Go build cache, and a nightly workflow fuzzes all four
  targets. `codegen-live.yml` keeps credentials on the steps that use them and
  moves the MySQL password from argv to `MYSQL_PWD`.
- `go.mod` pins `toolchain go1.27.5` and the workflows install that exact
  version: statement coverage shifts between Go patch releases, so the floor
  gate and the developer must run the same compiler.
- **Diff** - [`v0.3.9...v0.3.10`](https://github.com/denisaditya0/squill/compare/v0.3.9...v0.3.10) (8 commits).

### Upgrade notes

- No call-site changes required. The `Or` fix changes rendered SQL for the
  better: a query that compensated by wrapping groups in `And(...)` renders
  exactly as before, and one that relied on the unparenthesised form was
  already returning the wrong rows.

## [0.3.9] - 2026-12-22

Post-audit `exec` hardening: struct scanning resolves its column→field plan
once per result set, and the prepared-statement cache no longer serialises
unrelated statements. No breaking change.

### Added

- `exec.NewStmtCacheLimit(src, max)` bounds a `StmtCache`: the earliest-inserted
  statement is closed and evicted, and a later call re-prepares it instead of
  observing a closed statement. `StmtCache.Len()` reports cached statements.
  `NewStmtCache` stays unbounded, which suits fixed statement shapes but leaks
  under paginated SQL.

### Changed

- `exec.StmtCache` prepares outside the cache lock (no unrelated statement
  queues behind a slow prepare), same-SQL waiters abandon the wait when their
  context is done, and a failed prepare is no longer cached.
- `exec.StructAll` resolves the column→field mapping once per result set and
  reuses one destination slice across rows: scanning 100 rows drops from 219 to
  22 allocations per query. The mapping is cached per struct type and column
  shape (bounded at 32 shapes per type). Results are unchanged, including
  embedded-pointer fields, which are still allocated per row.
- `StmtCache.Close` during an in-flight prepare closes the racing statement and
  returns `ErrStmtCacheClosed` to that caller.

## [0.3.8] - 2026-12-22

Codegen slice 9: post-audit hardening from the security and performance review
of `0.3.7` ([`audit-0.3.7.md`](audit-0.3.7.md)). No public API changes beyond the
additive `gen.WriteFiles`/`gen.GeneratedHeader`.

### Security

- **Harvest SQL no longer puts schema names in the comment header**; a name with
  a newline could terminate `--` and the remainder executed on multi-statement
  clients. Names are escaped only as dialect-aware SQL literals (control/NUL
  rejected everywhere, backslash rejected for PostgreSQL/MySQL, non-ASCII
  rejected for MySQL).
- **Type-map `go` values are validated** against a strict type-expression
  grammar, so a tampered `catalog/codegen/*.json` cannot inject Go declarations;
  `cmd/catalog` now validates with the generator's parser instead of a divergent
  copy.
- **Oracle introspection runs in an explicit read-only transaction**;
  `SET TRANSACTION READ ONLY` under autocommit was a no-op.
- **Output writes are atomic and ownership-checked** (`gen.WriteFiles`): a file
  without the generated-code header is never overwritten, symlinks are replaced
  rather than followed, and a stale generated `rows.go` is removed.
- **DSN redaction now also removes the password** (raw and percent-encoded), not
  just the full DSN string.

### Fixed

- **Wide catalogs**: duplicate-column detection in harvest is O(1) per row
  (was O(n²)), DDL duplicate/ALTER lookups use a per-namespace table index,
  normalized type keys are cached, and collision descriptions are built lazily.
- **`db` tags round-trip exotic column names** (`"`, `\`, `,`, newline) via
  `strconv.Quote`, instead of producing tags `reflect.StructTag` misparses.
- **`goName` filters combining marks** (`İstanbul` no longer produces invalid Go)
  and `validPackage` rejects `_`, `time`, `sql` and `json`.
- **`file:` DSNs** use the first line with a 64 KiB cap; extra non-empty lines are
  an error.
- **Introspection is bounded** at 1,000,000 rows / 256 MiB, and parsing works on
  `[]byte` so the harvest input is no longer copied into a full string.
- **Diagnostics quote identifiers** (`%q`) so DB-controlled names cannot inject
  terminal escapes or forge log lines.

### Internal

- `gen/bench_test.go`: wide-catalog benchmarks (`ParseHarvestWide` 10k columns,
  `ParseDDLWide` 500 tables, `GenerateWide` 8000 columns).
- `scripts/livecheck.ps1`: pinned driver versions, random temp directory,
  JSON-encoded `replace` path.
- `docs/audit-0.3.7.md` records both audits and the findings deferred to `0.4.0`
  (core/exec/site micro-optimizations, CI deduplication and token scoping).

## [0.3.7] - 2026-12-22

Codegen slice 8: hardening - fuzz coverage for every parser, DSN redaction, a
live workflow spanning PostgreSQL/MySQL/SQLite, and a generated codegen section
on the Pages site. No public Go API changes. This completes the `0.3.x` line.

### Added

- **Fuzz targets for every parser**: `FuzzParseDDL`, `FuzzParseSchemaJSON`,
  `FuzzParseHarvest`. A successful DDL parse must be valid *and* deterministic;
  a 5s pass ran ~79k inputs without a panic or invariant break.
- **DSN redaction in driver errors**: `gen.Introspect`/`Run` replace any resolved
  DSN echoed by a driver with `<dsn>` before wrapping, so a chatty driver cannot
  leak credentials into logs.
- **`Codegen live` workflow now covers PostgreSQL, MySQL and SQLite**: each job
  creates the fixture schema, harvests through the vendor client (`psql -At`,
  `mysql -N -B -r`, `sqlite3`), generates, and diffs against the committed
  fixture. Oracle remains a manual `sqlplus` check.
- **Generated Pages codegen section**: `index.html` now shows the dialect type
  maps (179 mapped types across 5 dialects), the harvest client per dialect, and
  links to the runnable codegen examples, all derived from `catalog/codegen` and
  `features.go` at build time.

### Docs - `0.3.7`

- `codegen.md` records the fuzz/redaction guarantees and the widened live
  workflow; `security.md` documents the `<dsn>` redaction.

## [0.3.6] - 2026-12-22

Codegen slice 7: `-ddl` for MySQL, SQLite and Oracle 12c/11g, explicit namespace
rules, and a live Oracle harvest check on 26ai Free and 11g XE. No public Go API
changes.

### Added

- **`-ddl` for MySQL, SQLite and Oracle 12c/11g**: the same positioned parser
  and fail-closed diagnostics as PostgreSQL, with dialect-aware grammar.
- **MySQL**: backtick identifiers, `AUTO_INCREMENT` (identity), `ON UPDATE
  CURRENT_TIMESTAMP`, inline `KEY`/`INDEX`/`FULLTEXT`/`SPATIAL` elements and
  `UNIQUE KEY name (...)`, plus physical table options (`ENGINE=`,
  `DEFAULT CHARSET=`, `COLLATE=`, `AUTO_INCREMENT=`, `COMMENT=`, ...).
- **SQLite**: `WITHOUT ROWID`, `STRICT`, `AUTOINCREMENT` (identity), affinity
  type names; unqualified tables default to `main`.
- **Oracle**: `ENABLE`/`DISABLE`, `USING INDEX [TABLESPACE]`, `DEFERRABLE`/
  `INITIALLY`, `NOVALIDATE`, `SEGMENT CREATION`, `PCTFREE`/`INITRANS`/
  `STORAGE (...)`/`TABLESPACE`; unquoted names fold to upper case.
- **Explicit namespaces**: MySQL accepts `USE db;` and requires qualified names
  otherwise; Oracle requires `SCHEMA.TABLE`; both fail closed with a clear
  message rather than guessing the connected database/schema.
- **Oracle harvest live check**: `harvest -dialect oracle12 -schema sys` ran
  read-only against Oracle 26ai Free (25,393 rows) **and** `-dialect oracle11`
  against Oracle 11g XE (10,253 rows) through `sqlplus`. Findings fixed:
  hidden/virtual columns with `COLUMN_ID = NULL` are excluded; the primary-key
  probe uses a `LEFT JOIN` instead of a correlated `EXISTS` (the EXISTS form
  made 11g sit for minutes); and `SYS.ARGUMENT$` (`PROCEDURE$` vs `PROCEDURE#`)
  correctly trips the identifier-collision error.

### Fixed

- **MySQL DDL types leaked `AUTO_INCREMENT`** into the type text (it was not a
  constraint keyword); it now marks the column as an identity column.
- **Oracle hidden columns** produced a `squill-harvest/1` row with an empty
  position, which failed parsing; they are now excluded.
- **Oracle primary-key probe** used a correlated `EXISTS` that made Oracle 11g
  take minutes for the SYS catalog; it is a `LEFT JOIN` against the PK columns
  now (26ai output is byte-identical, 11g returns in seconds).
- **MySQL table options after `)`** were rejected as "unsupported table
  option"; the documented option set is now parsed and ignored.

### Docs

- `codegen.md` DDL section rewritten per dialect, including qualification
  rules; `reference.md`, README and release notes updated. Oracle 26ai and 11g
  XE harvest are documented as live-verified.

## [0.3.5] - 2026-12-22

Codegen slice 6: `harvest` for MySQL, SQLite and Oracle 12c/11g, so all five
dialects can generate schema code from a live database without a Go driver. No
public Go API changes.

### Added

- **`harvest` for MySQL, SQLite and Oracle 12c/11g**: schema-scoped read-only
  SQL emitting the same `squill-harvest/1` stream as PostgreSQL - one row per
  column with namespace, table, column, type, nullability, primary-key flag and
  position.
- **Dialect-aware `-schema`**: MySQL defaults to `DATABASE()` (or explicit
  databases, `*` excludes system schemas); SQLite only has `main`
  (other names are rejected); Oracle defaults to `CURRENT_SCHEMA`, folds
  unquoted names to upper case, and `*` excludes the system owners.
- **Client-specific pipelines documented**: `psql -At`, `mysql -N -B -r`
  (`-r` is required: batch mode escapes tabs as `\t`), `sqlite3`, and `sqlplus`
  with `SET PAGESIZE 0 FEEDBACK OFF HEADING OFF LINESIZE 32767 TRIMSPOOL ON`.
- **SQLite honestly reports primary keys as NOT NULL** (`pk > 0` overrides the
  pragma's `notnull=0`), matching every other dialect and the DDL parser's
  normalization; a bare `INTEGER PRIMARY KEY` otherwise generated a `*int64`.
- Tests: SQL-shape and schema-filtering tests per dialect; hand-written TSV
  fixtures for SQLite/MySQL/Oracle12/Oracle11; and live-output fixtures
  (`sqlite_live.tsv`, `mysql_live.tsv`) that must generate exactly the same
  code as the hand-written ones.
- **Verified live**: sqlite3 (declared types + PK quirks) and MySQL 8.4.13
  (`column_type` spellings, unsigned integers, `ENUM`, `JSON`, `TIMESTAMP`).
  Oracle 12c/11g SQL is covered by unit tests and parses its fixtures, but is
  **not live-verified** in this release (see `docs/codegen.md`).

## [0.3.4] - 2026-12-22

Codegen slice 5: public `squill/gen` plus `-dsn` live introspection through
`database/sql`. First public API freeze of the generator (`gen.Config`).

### Added

- **Public `squill/gen`** (promoted from `internal/codegen`, `Config` frozen):
  `Schema` model, `ParseSchemaJSON`, `ParseDDL`, `ParseHarvest`,
  `ParseSchemaDocument`, `HarvestSQL`, `MergeSchemas`, `LoadTypeMap`,
  `Generate`, and the new `Run`/`Introspect` live path.
- **`-dsn` live introspection** through `database/sql`: the caller links the
  driver (`pgx`, `lib/pq`, ...), so squill stays dependency-free. `unknown
  driver` errors explain how to link one.
- **DSN policy**: `-dsn env:NAME` or `-dsn file:PATH` only; literal DSNs are
  rejected before connecting, and errors never repeat the value.
- **Introspection safety**: one connection, 30s default timeout (`-timeout`),
  read-only session per dialect, text-only scans, and the same
  `squill-harvest/1` query as the driver-free `harvest`, so both paths cannot
  drift.
- **`internal/fakedriver`**: stdlib-only `database/sql` driver for L0 tests -
  query recording, programmable rows, no network.
- **`scripts/livecheck.ps1`**: L3 driver-parity harness; builds a throwaway
  module with the real driver and calls `gen.Run`.
- Tests: L0 end-to-end for the live path (read-only statement, query shape,
  DSN forms, secret-free errors) plus `Run` writing both files with warnings.
- **Verified against PostgreSQL 16.16**: `pgx` and `lib/pq` produced
  byte-identical `schema.go` and `rows.go` (L3 parity), matching the committed
  golden.

### Docs - `0.3.4`

- `docs/reference.md` gains a public `squill/gen` section; README layout lists
  the package; security notes cover the DSN policy and read-only session.

## [0.3.3] - 2026-12-22

Codegen slice 4: `harvest` for PostgreSQL - live introspection without a driver.
No public Go API changes.

### Added

- **`squill-gen harvest`** (PostgreSQL): prints a read-only, schema-scoped
  query whose output is a `squill-harvest/1` stream - one tab-separated row per
  column (`namespace, table, column, type, nullable, primary_key, position`),
  plus `#squill-harvest/1` / `#dialect` header rows. The SQL is printed, never
  executed by squill: no driver, no DSN, `go.mod` untouched.
- **`-json` auto-detects** a JSON document (`squill-schema/1`) or a harvest TSV
  stream, so the same generator consumes hand-written docs, DDL and live
  introspection output.
- **`squill-harvest/1` parsing**: columns ordered by `position` (not row
  order), primary keys reconstructed, and fail-closed diagnostics for field
  counts, duplicate positions/columns, bad booleans/positions, empty
  identifiers, NUL bytes and dialect conflicts.
- **Codegen live workflow** (`.github/workflows/codegen-live.yml`, manual +
  weekly): real PostgreSQL 16 service, `harvest` -> `psql -At` -> `-json` ->
  diff against the committed golden.
- Tests: harvest TSV fixture must generate the identical `schema.go` as the
  JSON and DDL fixtures; a second fixture (`pg_live16.tsv`) is verbatim
  PostgreSQL 16.16 output; harvest SQL escaping/scoping tests; CLI tests for
  the subcommand and TSV equivalence/conflicts.
- **Verified against PostgreSQL 16.16** (live, `CREATE EXTENSION ltree` schema):
  `harvest` → `psql -At` → `-json` produced a golden-identical `schema.go`,
  including real `format_type` spellings.

### Docs - `0.3.3`

- Harvest carries **columns and primary keys only**; unique/FK metadata needs
  `-ddl` or a hand-written JSON document (documented in `codegen.md`).

## [0.3.2] - 2026-12-22

Codegen slice 3: `rows.go` row structs with `db` tags for `exec.StructScan`.
No public Go API changes (the generator is still internal).

### Added

- **`-rows`**: emits `rows.go` with one struct per table for
  `exec.StructAll`/`exec.StructScan` - `db:"<column>"` tags, fields in column
  order, nullable columns rendered by `-null-style` (`*T` or `sql.Null[T]`),
  aliases reused from `schema.go`, and no `squill` import.
- **`-row-suffix`** (default `Row`): struct names are `<TableVar><Suffix>`
  (`UsersRow`, `PublicUsersRow` with multiple namespaces). No singularization:
  mechanical naming avoids `status` -> `Statu`.
- **Name collisions fail closed**: a struct name clashing with a table var,
  alias or another struct is an error with both sources named; two columns
  mapping to one struct field is an error too.
- Tests: committed `rows.go` golden, plus a compile-and-run test that reflects
  every generated struct and asserts its `db` tags/field names; CLI tests cover
  `-rows`, `-null-style sql`, `-row-suffix` and the collision failure.
- `ExampleGenerate_rows` publishes the row-struct output on the Pages examples
  page (asserted `// Output:`, like every other site snippet).

## [0.3.1] - 2026-12-22

Codegen slice 2: the PostgreSQL `-ddl` source - a positioned lexer/parser for
the documented DDL subset, allowlisted no-op statements, fail-closed
diagnostics and multi-file merging. No public Go API changes.

### Added

- **`-ddl` (PostgreSQL)**: hand-written positioned lexer + parser for the
  documented DDL subset - `CREATE TABLE [IF NOT EXISTS]`, column constraints
  (`NOT NULL`, `DEFAULT`, `PRIMARY KEY`, `UNIQUE`, `REFERENCES ... ON
  DELETE/UPDATE`, `CHECK`, `GENERATED ... AS IDENTITY`), table constraints,
  `CREATE SCHEMA`, `ALTER TABLE ... ADD [COLUMN]`, and `-ddl` repeated across
  files (`MergeSchemas`, duplicate tables rejected).
- Allowlisted statements are parsed then ignored (`CREATE INDEX`/`EXTENSION`/
  `SEQUENCE`, `COMMENT ON`, `GRANT`/`REVOKE`, `SET`, `USE`, `DROP TABLE`);
  everything else fails closed with `file:line:col` diagnostics.
- `PRIMARY KEY` and identity columns normalize to `NOT NULL`; type text is
  captured verbatim so `varchar(120)`, `numeric(12,2)`,
  `timestamp(6) with time zone` and `text[]` reach the type map unchanged.
- Tests: `testdata/ddl/pg/schema.sql` must generate the **same** `schema.go`
  as the JSON fixture; a CLI-level equivalence test; an error table for every
  rejected form; identifier-folding and quoted-identifier tests.
- `catalog/codegen/postgresql.json`: added the `int` alias (`int4`/`integer`
  were already mapped).

### Docs

- Codegen examples (`internal/codegen/example_test.go`: `ParseSchemaJSON`,
  `ParseDDL`, `ParseDDL.unsupported`, `Generate`) are published on the
  generated `examples.html`; `internal/site` now maps example directories to
  display packages (`exampleSources`), so the page lists a `codegen` section.
  Their `// Output:` blocks are asserted by `go test`, so no site snippet can
  drift from real output.

## [0.3.0] - 2026-12-22

Codegen slice 1: offline `squill-schema/1` JSON -> `schema.go`, plus the
dialect type maps. No public Go API changes (the generator stays internal
until `0.3.4`).

### Added

- **`cmd/squill-gen`** with the `-json` source: reads a `squill-schema/1`
  document, emits `schema.go` containing `squill.NewTable` /
  `squill.NewField[T]` declarations, sorted and `go/format`-ed. Output embeds
  no timestamps, versions or DSNs, so regeneration is a byte-identical no-op.
- **`internal/codegen`**: schema model, schema-JSON decoder (unknown keys and
  missing `nullable` are errors), naming rules (fixed initialism list, errors
  on collisions), namespace/table filters (`path.Match`), pointer or
  `sql.Null[T]` nullable style, and `-strict` unknown-type handling.
- **`catalog/codegen/<dialect>.json`** type maps for PostgreSQL, MySQL,
  SQLite and Oracle 12c/11g, validated by `cmd/catalog` (known dialect, no
  duplicate SQL names, imports limited to `time`/`encoding/json`/`database/sql`).
- **Unknown SQL types** become declared byte-slice aliases (`type Ltree []byte`)
  usable as `NewField[Ltree]`, with a warning; `-strict` turns them into
  errors. `squill.NativeType` returns a `Type` value and cannot be a `Field[T]`
  type argument, so it is not used here.
- Tests: golden output, determinism (three runs byte-equal), `go/format`
  idempotence, a real `go build` of the generated package against squill, and
  failure cases for JSON parsing, type maps, collisions and filters.

### Changed

- `cmd/catalog` now reports codegen type-map coverage per dialect.
- [`docs/codegen.md`](docs/codegen.md) is the operative specification
  (`0.3.0`-`0.3.6` slices, schema JSON v1, DDL subset, L0-L3 test layers).
- **Roadmap renumbered**: `0.4.0` is now **pre-1.0 API hardening + conformance**
  (parameter budget + chunking, typed `Where(...Expr)`, real-engine conformance
  CI) and migration tools moved to `0.5.x`, pushing
  SQL-first import/advisor to `0.6.0` and dialect expansion to `0.7.0`; `0.4.0`
  is the last window for breaking changes. `DB.Interpolate` is deferred (see
  [`docs/roadmap.md`](docs/roadmap.md)).

### Fixed

- **README**: the "Prepared statement + struct scanning" sample was outside its
  code fence and rendered as plain text between a stray pair of fences.

### Docs

- **Package documentation** now lives in `doc.go` and is expanded for pkg.go.dev:
  the single render pass and placeholder numbering, the trust boundaries (bound
  values, code-defined identifiers, deterministic emulation or
  `*UnsupportedError`), a runnable example, built-in and custom dialects,
  `squill/exec`, and links to the reference and security docs.
- `README`: install pin updated to `v0.2.11`, the Go 1.27 requirement stated,
  and the roadmap section rewritten for the `0.3.0` → `0.6.0` plan (it still
  listed `0.2.x` work that had shipped).

## [0.2.11] - 2026-12-22

Final `0.2.x` maintenance: require Go 1.27; no API changes.

### Changed

- `go.mod` now requires **Go 1.27** (was 1.24). CI and Pages read
  `go-version-file: go.mod`, so they follow automatically; zero dependencies
  and no public API changes.

## [0.2.10] - 2026-12-22

Final `0.2.x` slice: remaining example layers, custom-dialect builder,
security/trust-boundary docs and hardening (SQLite/PostgreSQL literal and
multibyte reviews, fuzz, race tests, catalog 221/221).

### Added

- **Custom dialect builder**: `squill.NewDialect(name)` + chained `Quote`,
  `Placeholder`, `Pagination`, `Features`, `Types`, `Identity`, `Upsert`,
  `StringAgg` and capability setters (`LockOf*`, `Interval*`, `JSONAgg`,
  `BitXorOperator`, `TemporaryTable`, `GeneratedStored`, `IndexUsing*`,
  `SequenceValue*`, `CycleRequiresUsing`, `AlterAs*`, `InsertModifiers`,
  `Cascade`, `LikeEscape`, `BackslashEscapes`) validated in `Build()`;
  incomplete feature cells, unknown features, unmapped types and omitted
  required functions fail closed. Caller maps are copied.
### Security

- **MySQL inline literals are ASCII-only**: legacy client charsets (GBK/SJIS)
  can encode a character whose trailing byte is `0x5c`, where bytewise
  backslash doubling would consume the closing quote. Since the connection
  charset is unknowable at render time, any byte `>= 0x80` in a MySQL DDL
  default or `StringAgg` separator now fails with
  `MySQL string literals must be ASCII`; non-ASCII data belongs in bound values.
  Other dialects keep SQL-standard quote doubling and accept Unicode literals.
- **PostgreSQL inline literals reject backslash**: with
  `standard_conforming_strings=off` a trailing `\` could escape the closing
  quote. `LIKE ... ESCAPE` now renders an explicit `E'\\'` literal, so it is
  safe regardless of the server setting.
- **Index access methods** (`CreateIndex.Using`) must be a single identifier
  (dots/spaces rejected), not a dotted path.

### Changed

- **`docs/roadmap.md`**: added a jOOQ / SeaQuery feature-by-feature
  reconciliation for the 0.2.10 surface, with explicit non-goals and the one
  remaining design gap (render retargeting in `0.4.0`).
- **`docs/security.md`**: trust-boundary and checklist now cover the literal
  and identifier sinks added since 0.2.4 — `AtTimeZone` zone, `NextVal`/
  `CurrVal` sequence names, CTE `Cycle` values, `COLLATE`/window/constraint/
  view/sequence/schema identifiers, index `USING` methods, interval-unit
  allowlist and inline counts — plus the DDL "expressions cannot bind" rule.
- **`docs/adding-a-dialect.md`**: documents the mandatory `Dialect` methods
  (including `RenderType`) and the optional capability interfaces
  (`tiesPaginator`, `lockOfStyler`, `intervalStyler`, `jsonAggNamer`,
  `bitXorNamer`, `alterStyler`, `tempTabler`, `generatedColumnStyler`,
  `indexUsingPlacer`, `sequenceValueStyler`, `cycleClauser`, `cascadeStyler`)
  with their fail-closed behavior when omitted.

### Tests

- `fuzz_raw_test.go`: `FuzzRawPlaceholders` pins the `Raw` contract — each
  unescaped `?` consumes exactly one bound arg, `??` is a literal `?`, and any
  mismatch is an error; ran 10s locally (~190k execs) without failures.
- **`exec/example_test.go`** (new): `Example_structAll` and `Example_prepare`
  run against an in-file fake `database/sql/driver` (no third-party deps) and
  show `exec.StructAll`, `exec.Prepare`/`Stmt.SQL`/`StmtAll` in godoc form.
- **`examples_dml_extra_test.go`**: `INSERT ... SELECT`, `DefaultValues`,
  `DoNothing`, `OnConstraint`, `UPDATE ... FROM`, `DELETE ... USING` across all
  five dialects (including the fail-closed errors).
- **`examples_ddl_extra_test.go`**: `TRUNCATE`, `DROP TABLE ... IF EXISTS
  CASCADE`, `DROP INDEX IF EXISTS`, CTAS, `DROP VIEW IF EXISTS`,
  `DROP SEQUENCE IF EXISTS` across all five dialects.
- **Remaining example layers** (same per-dialect format): 
  `examples_functions_test.go` (`FILTER` vs `CASE` emulation, `StringAgg` per
  dialect, `PERCENTILE_CONT`/`WITHIN GROUP`, rank family/`LAG`/`LEAD`),
  `examples_predicates_test.go` (`CASE`, `CAST`, `LIKE`, `IN`,
  `IS DISTINCT FROM` emulation, `ANY (subquery)`, row values),
  `examples_setops_test.go` (`INTERSECT`, `EXCEPT`/`MINUS`, parenthesized
  branches, `VALUES` statement), `examples_raw_types_test.go`
  (`Raw`/`RawSQL` with `??`, full logical type matrix vs unsupported extras).
  `printDialects` moved to `examples_helper_test.go` and renders
  `BuiltinDialects()`, so newly registered dialects appear automatically.
- **Concurrency / race**: `concurrency_test.go` (parallel `ToSQL` on one
  statement, parallel `Clone` extension independence, shared expression
  rendering across dialects) and `exec/concurrency_test.go` (concurrent
  `StmtCache` use); `go test -race ./...` passes for every package.
- **Multibyte legacy review**: `mysql_multibyte_test.go` covers GBK/SJIS byte
  pairs ending in `0x5c`/`0x27`, any non-ASCII MySQL literal, unchanged ASCII
  escaping, and PostgreSQL Unicode literals (PostgreSQL additionally rejects
  backslash literals; `LIKE ... ESCAPE` uses `E'\\'`).
- **Custom dialects**: `custom_dialect_test.go` builds a bracket-quoted
  `@pN` dialect, renders SELECT/DDL through it, exercises optional capability
  setters (JSON aggregate, XOR, `OF` lock, interval frames), and pins Build
  validation (missing/unknown features, required functions, map copying).

## [0.2.9] - 2026-12-22

Join/condition file split, DDL split, call-order/interchange tests and the
examples expansion (42 per-dialect examples).

### Changed

- **`join.go`**: join types, `joinClause`, all `InnerJoin/LeftJoin/RightJoin/
  FullJoin/CrossJoin` (+ `*JoinUsing`, `Natural*Join`) builders and the join
  writer moved out of `select.go` with no API change, so the SELECT writer and
  the join algebra each have one home.
- **`conditions.go`**: `appendConds`, `writeCondList` and `writeCondClause`
  moved out of `expr.go`/`select.go`; `SELECT WHERE/HAVING` and the
  UPDATE/DELETE/INSERT-upsert `WHERE` emitters now share one helper, so
  statement writers only decide clause order instead of repeating
  `if len(...) { write(" WHERE "); list }`.
- New `join_test.go`: `TestJoinCallOrderIndependence` (joins requested after
  `Where`/`OrderBy`/`Limit`/`ForUpdate` still render between `FROM` and `WHERE`,
  including a late `.From(...)`) and `TestJoinVariants` (ON/USING/NATURAL/CROSS,
  mixed forms, empty-USING error); `ExampleSelectBuilder_InnerJoin` and
  `ExampleSelectBuilder_InnerJoinUsing` publish to the examples page.
- **Examples page source**: `cmd/site` now scans every `*_test.go` per package
  (sorted, declarations in source order) instead of only `example_test.go`, so
  examples can be organized by concern (`examples_ddl_test.go`,
  `examples_dml_test.go`, ...) and still publish to one `examples.html` section;
  `TestExtractExamplesScansAllTestFiles` pins the ordering.
- **Examples expansion, batch 1** (`examples_queries_test.go`): nine runnable,
  output-asserted package examples that render the same query for all five
  built-in dialects side by side - multi-aggregate `GROUP BY`/`HAVING`/`ORDER
  BY`, recursive CTE, set operations, window frame, pagination, locking
  (including SQLite's `*UnsupportedError`), upsert (`ON CONFLICT`,
  `ON DUPLICATE KEY`, `MERGE`), `CREATE TABLE`, and `EXTRACT`/`COLLATE`
  rejections. They are generated into `examples.html` by `cmd/site`
  automatically.
- **Examples expansion, batch 2**: `examples_ddl_test.go` (named constraints,
  ALTER, index expressions/`DESC`/`INCLUDE`, views, sequences, schemas),
  `examples_dml_test.go` (insert modifiers, `TargetWhere`, update/`RETURNING`),
  `examples_cte_test.go` (`MATERIALIZED`, `SEARCH`, `CYCLE ... USING`),
  `examples_select_test.go` (`SELECT INTO`, `ROLLUP`+`GROUPING`, scalar/`EXISTS`
  subqueries), `examples_expressions_test.go` (`EXTRACT`, named window +
  `EXCLUDE`), plus `pg.ArrayContains` in `pg/example_test.go`. Every example
  prints all five dialects (including the `*UnsupportedError` contract) and is
  auto-published to `examples.html`.
- **DDL file split**: `ddl.go` now only holds `DROP TABLE`/`TRUNCATE`;
  `index.go` owns `CREATE/DROP INDEX` (+ expressions/`DESC`/`INCLUDE`/`USING`/
  `CONCURRENTLY`); `alter.go` owns `ALTER TABLE`, `ColumnOption` and
  `ConstraintKind`. Pure moves, no API change.

## [0.2.8] - 2026-12-22

DDL completion, CTE `SEARCH`/`CYCLE` extras and `SELECT ... INTO`.

### Added

- **`CREATE TABLE` named constraints**: `NamedPrimaryKey`, `NamedUnique`,
  `NamedCheck`, `NamedForeignKey(name, cols, refTable, refCols...)` render
  `CONSTRAINT "name" ...`; chain after `.Table()` (or on the `ForeignKeyBuilder`).
- **`ALTER TABLE` completion**: `AddColumn` now takes `ColumnOption`s
  (`WithNotNull`, `WithDefault`, `WithDefaultExpr`, `WithIfNotExists`),
  `DropColumnIfExists`, and MySQL kind-aware `DropConstraint(name,
  ConstraintUnique|Check|ForeignKey|PrimaryKey)` (`DROP INDEX`/`DROP CHECK`/
  `DROP FOREIGN KEY`/`DROP PRIMARY KEY`).
- **`DROP TABLE ... CASCADE` / `RESTRICT`**: `DropTable(t).Cascade()` renders
  `CASCADE` on PostgreSQL and `CASCADE CONSTRAINTS` on Oracle (dialect data);
  `.Restrict()` is PostgreSQL only (MySQL's CASCADE is a no-op there, so squill
  fails closed).
- **Sequence values**: `NextVal("s")` / `CurrVal("s")` render
  `nextval('s')`/`currval('s')` on PostgreSQL and `"s".NEXTVAL`/`"s".CURRVAL` on
  Oracle (`FeatureSequenceValues`).
- **Index methods / concurrency**: `CreateIndex(...).Using("btree")` (PG
  `ON t USING m`, MySQL `ON t (...) USING m`) and `.Concurrently()` (PostgreSQL
  only), both code-constant validated.
- **`WITH CHECK OPTION`**: `CreateView(...).WithCheckOption()` (PG/MySQL/Oracle;
  SQLite fails closed).
- **Schemas**: `CreateSchema(name).IfNotExists()` and
  `DropSchema(name).IfExists().Cascade()` (PG/MySQL; SQLite/Oracle
  `*UnsupportedError`; `CASCADE` PG only).
- **CTE `SEARCH`/`CYCLE`**: `SearchDepthFirst`/`SearchBreadthFirst(by, set)` and
  `Cycle(by, set, to, def).CycleUsing(path)` (PG 14+/Oracle; PostgreSQL's CYCLE
  requires `USING` — `FeatureCTECycleUsing`; MySQL/SQLite fail closed).
- **`SELECT ... INTO`**: `SelectBuilder.Into(table)` renders
  `SELECT ... INTO "t" FROM ...` (PostgreSQL only).

### Changed

- `FeatureAlterDropConstraint` is now native on MySQL (kind-aware rendering);
  behavior tests pass `ConstraintKind`.
- New dialect data: DROP cascade/restrict keywords, index `USING` placement,
  sequence-value style and whether `CYCLE` requires `USING` — no dialect-name
  branches in nodes.
- Catalog: the 9 planned DDL forms are implemented and tracked; added
  `cte.search`, `cte.cycle`, `select.into`, fixed `ddl.schema` dialects →
  **221/221 implemented (100%)**.

### Tests

- `ddl28_test.go`: named constraints across dialects, AddColumn options and
  IF NOT EXISTS per dialect, DropColumnIfExists, DROP TABLE CASCADE/RESTRICT,
  NEXTVAL/CURRVAL (incl. escaping), index USING/CONCURRENTLY, WITH CHECK
  OPTION, schemas, CTE SEARCH/CYCLE/USING (and rejections), `SELECT INTO`.
- `features_test.go`: behavior cases for the 16 new features across all five
  dialects; every cell verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40,
  Oracle 23ai and Oracle 11g.

## [0.2.7] - 2026-12-22

DDL depth: ALTER actions, views, sequences, CTAS/temporary/generated columns,
index expressions/`DESC`/`INCLUDE`, MySQL insert modifiers, and the catalog
brought up to date (209/218 implemented, 9 planned DDL forms).

### Added

- **`ALTER TABLE` actions**: `AlterColumn(name, type)`, `ColumnDefault`,
  `ColumnDefaultExpr`, `DropColumnDefault`, `SetNotNull`, `DropNotNull`,
  `AddUnique`, `AddCheck`, `AddForeignKey`, `DropConstraint`, `RenameTable`.
  PostgreSQL uses `ALTER COLUMN`/`ADD CONSTRAINT`/`DROP CONSTRAINT`, MySQL
  `MODIFY COLUMN` plus `ALTER COLUMN ... SET/DROP DEFAULT`, and Oracle
  `MODIFY (...)`; per-feature cells gate the dialects that lack a form
  (`FeatureAlterColumnType/Default/NotNull/AddConstraint/DropConstraint/
  RenameTable`). DDL expressions reject bound parameters.
- **Views**: `CreateView(name, query)` with `.OrReplace()`, `.IfNotExists()`,
  `.Columns(...)`, and `DropView(name).IfExists()`. `OR REPLACE` is native on
  PostgreSQL/MySQL/Oracle, `IF NOT EXISTS` on SQLite, `DROP VIEW IF EXISTS` on
  PostgreSQL/MySQL/SQLite (Oracle fails closed; 23ai added it but 12c–19c did
  not).
- **Sequences**: `CreateSequence(name).Start/IncrementBy/MinValue/MaxValue/
  Cache/Cycle()` and `DropSequence(name).IfExists()` (PostgreSQL, Oracle).
  Oracle requires an explicit `MaxValue()` when cycling (verified ORA-04015),
  so squill returns a clear error instead of emitting rejected SQL.
- **`CREATE TABLE AS SELECT`**: `CreateTableAs(table, query).Temporary()
  .Columns(...)`, sharing the outer statement's bind numbering.
- **Temporary tables**: `CreateTable(...).Temporary()` renders
  `CREATE TEMPORARY TABLE` on PostgreSQL/MySQL/SQLite and
  `CREATE GLOBAL TEMPORARY TABLE` on Oracle (dialect data).
- **Generated columns**: `Column(...).GeneratedAs(expr)` renders
  `GENERATED ALWAYS AS (...) STORED` on PostgreSQL/MySQL/SQLite and `VIRTUAL`
  on Oracle; cannot combine with `Default`/`Identity`, and the DDL bind check
  rejects parameters.
- **Index depth**: `.Expressions(...)` (functional indexes; MySQL emits its
  double-parenthesised form), `.Descend(cols...)` (`DESC` key parts) and
  `.Include(cols...)` (PostgreSQL only).
- **MySQL/SQLite insert modifiers**: `.Ignore()` (`INSERT IGNORE`,
  `INSERT OR IGNORE`) and `db.ReplaceInto(t)` (`REPLACE INTO`,
  `INSERT OR REPLACE`); PostgreSQL/Oracle fail closed
  (`FeatureInsertIgnore`, `FeatureReplaceInto`).

### Changed

- **Catalog**: added 53 curated constructs covering the `0.2.3`–`0.2.7`
  surface (`exec` prepare/scan/stmt-cache, pagination/locking extras,
  window/aggregate extras, expression operators and types, insert modifiers,
  DDL depth incl. `DROP INDEX`) plus 9 `planned` DDL backlog entries
  (named constraints, `AddColumn` attributes, `DROP COLUMN IF EXISTS`, MySQL
  constraint kinds, `DROP TABLE CASCADE`, sequence values, index methods,
  `WITH CHECK OPTION`, schemas): **209/218 implemented (95.9%), 9 planned**.
  Statement/DDL syntax stays curated; only function and type inventories are
  harvested from server metadata (`catalog/SOURCES.md` documents the
  distinction).
- `InsertBuilder` head rendering goes through one prefix helper, so
  `Values`, `FromSelect` and `DefaultValues` paths all honour the modifiers.
- New dialect data: `alterStyle` (PG/MySQL/Oracle spellings), temporary-table
  keyword, generated-column storage form, MySQL index-expression parentheses,
  and insert-modifier prefixes — no dialect-name checks in nodes.

### Tests

- `ddl_extra_test.go`: every ALTER action per dialect (including Oracle
  `MODIFY (...)` and MySQL `MODIFY COLUMN`), views/sequences (including the
  Oracle `Cycle()`+`MaxValue` error), CTAS/temporary/generated columns,
  expression/`DESC`/`INCLUDE` indexes, insert modifiers, and misuse errors.
- `features_test.go`: behavior cases for the 21 new features across all five
  dialects; cells verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40,
  Oracle 23ai and Oracle 11g.

## [0.2.6] - 2026-12-22

Expression operators, extra types and the partial-index upsert predicate.

### Added

- **`COLLATE`**: `Collate(v, "name")` renders `(expr COLLATE "name")` with the
  collation identifier-quoted per dialect (PostgreSQL `"C"`, MySQL
  `` `utf8mb4_bin` ``, SQLite `"NOCASE"`). Oracle 12c–21c reject the operator,
  so the `oracle12`/`oracle11` profiles stay fail-closed
  (`FeatureCollate`); Oracle 23ai added it.
- **`AT TIME ZONE`**: `AtTimeZone(v, "UTC")` renders
  `(expr AT TIME ZONE 'UTC')` with the zone as an escaped code-constant literal
  (Oracle only accepts a literal). Native on PostgreSQL and Oracle 12c+/11g;
  MySQL/SQLite `*UnsupportedError` (`FeatureAtTimeZone`).
- **`EXTRACT`**: `Extract(field, expr)` with `ExtractYear` … `ExtractTimeZoneMn`
  constants renders `EXTRACT(YEAR FROM expr)`; the field is an allowlisted
  token, never user input. SQLite `*UnsupportedError` (`FeatureExtract`).
- **`INTERVAL` literals**: `IntervalValue(n, unit)` with the existing
  `IntervalYear`…`IntervalSecond` units renders `INTERVAL '1' DAY`
  (PostgreSQL/Oracle) and `INTERVAL 1 DAY` (MySQL); the count is inlined as a
  `uint64`. MySQL has no interval value expression and SQLite no interval type,
  so both return `*UnsupportedError` (`FeatureIntervalLiteral`).
- **Unary and bitwise operators**: `Neg`, `BitNot`, `BitAnd`, `BitOr`,
  `BitXor`, `ShiftLeft`, `ShiftRight`, all parenthesised. Bitwise
  `&`/`|`/`~`/`<<`/`>>` are native on PostgreSQL, MySQL and SQLite
  (`FeatureBitwise`); XOR is dialect data (PostgreSQL `#`, MySQL `^`; SQLite and
  Oracle `*UnsupportedError`, `FeatureBitwiseXor`).
- **Types**: `Time`, `TimeTZ`, `Bit(n)` and `IntervalType` join the logical Type
  DSL (PostgreSQL `TIME`/`TIMETZ`/`BIT(n)`/`INTERVAL`; MySQL `TIME`/`BIT(n)`;
  SQLite `TEXT`; Oracle `INTERVAL DAY TO SECOND`). Unmapped pairs fail at
  `RenderType` (`*UnsupportedError`), and `Bit(0)` is rejected.
- **Partial-index upsert predicate**: `OnConflict("email").TargetWhere(pred)`
  renders `ON CONFLICT ("email") WHERE pred DO ...` (PostgreSQL, SQLite;
  `FeatureUpsertTargetWhere`). Conditions are ANDed and bound, cannot be
  combined with `OnConstraint`, and MySQL/Oracle return `*UnsupportedError`.
- **PostgreSQL array operators**: `pg.ArrayContains` (`@>`),
  `pg.ArrayContainedBy` (`<@`), `pg.ArrayOverlaps` (`&&`); `ANY (array_expr)`
  composes through `squill.Any(v, op, rawArrayExpr)`.

### Changed

- `InsertBuilder.Clone()` deep-copies the upsert `targetWhere` slice, so adding
  a partial-index predicate to a clone cannot leak into the original.

### Tests

- `operators_test.go`: `COLLATE` across PG/MySQL/SQLite (including embedded
  quote escaping), `AT TIME ZONE` literal escaping, `EXTRACT` fields, `INTERVAL`
  literals and unit validation, all unary/bitwise operators with per-dialect
  placeholders and rejections, the new type mappings, and `TargetWhere`
  rendering/binding/errors for PG/SQLite plus MySQL/Oracle rejection.
- `features_test.go`: behavior cases for the seven new features across all five
  dialects; cells verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40,
  Oracle 23ai and Oracle 11g.
- `TestClauseOrderIndependence` proves builder calls render in canonical SQL
  order (`SELECT` → `FROM` → `JOIN` → `WHERE` → `GROUP BY` → `HAVING` →
  `WINDOW` → `ORDER BY` → pagination → locking) on every dialect, including
  multiple aggregates in `ORDER BY`/`HAVING` and the Oracle 11g ROWNUM wrap;
  `TestPGArrayOperators` covers the array operators and `ANY (array)`.

## [0.2.5] - 2026-12-21

Window and aggregate extras, plus a generated examples page.

### Added

- **Named windows**: `squill.Window(name, opts...)` builds a `WindowDef`,
  `SelectBuilder.Window(defs...)` emits the `WINDOW w AS (...)` clause (after
  HAVING, before ORDER BY), and `OverNamed(name)` on `WinFn`/`Agg` references it
  as `OVER "w"`. Native on PostgreSQL, MySQL, SQLite and Oracle 12c+; Oracle 11g
  returns `*UnsupportedError` (`FeatureNamedWindow`).
- **Window frame `EXCLUDE`**: `ExcludeCurrentRow()`, `ExcludeGroup()`,
  `ExcludeTies()`, `ExcludeNoOthers()` options. PostgreSQL/SQLite native;
  MySQL/Oracle return `*UnsupportedError` (`FeatureWindowFrameExclude`). An
  `EXCLUDE` without a frame clause is rejected.
- **`IGNORE NULLS` / `RESPECT NULLS`**: `.IgnoreNulls()` / `.RespectNulls()` on
  `WinFn` renders `FIRST_VALUE(x IGNORE NULLS) OVER (...)`. Oracle 12c+/11g
  native; other dialects return `*UnsupportedError` (`FeatureIgnoreNulls`).
- **RANGE interval bounds**: `PrecedingInterval(n, unit)` and
  `FollowingInterval(n, unit)` with `IntervalYear`/`Month`/`Day`/`Hour`/`Minute`/
  `Second`. Renders `INTERVAL '1' DAY` on PostgreSQL/Oracle and `INTERVAL 1 DAY`
  on MySQL (dialect data, not a node check); allowed only in `RangeBetween`;
  SQLite returns `*UnsupportedError` (`FeatureWindowRangeInterval`).
- **Curated rank functions**: `CumeDist()`, `PercentRank()`,
  `NthValue(v, n)` (n inlined).
- **Curated aggregates**: `ArrayAgg[T]` (PG), `JSONAgg` (PG `JSON_AGG`, MySQL/
  Oracle 12.2+ `JSON_ARRAYAGG`, SQLite `json_group_array`), `BoolAnd`/`BoolOr`
  (PG), and `Grouping(exprs...)` (PG/MySQL/Oracle).
- **Pages examples page**: `cmd/site` now generates `examples.html` by parsing
  every `example_test.go` (root, `pg`, `mysql`, `sqlite`, `oracle`, `exec`)
  with `go/parser` — function source, humanized title, and the asserted
  `// Output:` block. Examples are never executed while building the site, and
  the page is linked from the landing page and catalog nav.

### Changed

- `Agg` carries an optional capability `Feature` that is checked before
  rendering, and resolves the JSON aggregate's function name from the dialect
  (`jsonAggNamer`) instead of hardcoding one spelling.
- Interval literal rendering is dialect data (`intervalStyler`): standard
  `INTERVAL 'n' UNIT` vs MySQL `INTERVAL n UNIT`. Units are an allowlist
  (`IntervalYear`..`IntervalSecond`); `n` is inlined as a `uint64`.
- `SelectBuilder.Clone()` copies the new `windows` slice, so adding named
  windows to a clone cannot leak into the original.

### Tests

- `agg_window_test.go`: named windows across all five dialects (including the
  Oracle 11g rejection), multiple definitions with `ORDER BY` ordering, all four
  `EXCLUDE` modes, `IGNORE`/`RESPECT NULLS`, interval bounds for both interval
  spellings, misuse errors (named ref plus definition, empty name, `EXCLUDE`
  without frame, interval in a ROWS frame, unknown unit), and the curated rank/
  aggregate functions per dialect.
- `features_test.go`: behavior cases for the eight new features across all five
  dialects; every cell verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40,
  Oracle 23ai and Oracle 11g.
- `internal/site/site_test.go`: `TestParseExampleFile` (title/output/code
  extraction), `TestExtractExamplesSkipsMissingPackages`, and
  `TestRunWritesExamplesPage` (generated page + nav link + build log).

## [0.2.4] - 2026-12-21

Pagination and locking extras.

### Added

- **`WithTies()`** on `SelectBuilder`: renders `FETCH FIRST n ROWS WITH TIES`
  (PostgreSQL 13+, Oracle 12c+). `OFFSET n` becomes `OFFSET n ROWS`; `Limit()`
  and `OrderBy()` are required; other dialects return `*UnsupportedError`
  (`FeatureFetchWithTies`).
- **`ForNoKeyUpdate()` / `ForKeyShare()`**: PostgreSQL-only row-lock modes
  (`FeatureForNoKeyUpdate`, `FeatureForKeyShare`).
- **`ForUpdateOf(targets...)`**: `FOR UPDATE OF ...` narrowed to tables/aliases
  on PostgreSQL and MySQL (8.0.22+) or columns on Oracle. The same call takes
  `*Table`, `Col` or any `Field[T]`: a field renders as its table on
  PostgreSQL/MySQL and as `"table"."column"` on Oracle (`FeatureLockOf`).
  Without a lock mode it implies `ForUpdate()`.
- **`Wait(seconds)`**: Oracle `FOR UPDATE ... WAIT n` (`FeatureLockWait`); the
  existing nolock guard now covers it (`SkipLocked()/NoWait()/Wait()` require a
  lock mode).
- `WITH TIES` and row locking are rejected together on every dialect: Oracle
  forbids `row_limiting_clause` with `for_update_clause`, and squill refuses the
  combination everywhere rather than emit SQL one dialect rejects.

### Changed

- Pagination now runs through a shared `compilePagination` pass so the
  `WITH TIES` form reuses the nested-placeholder bookkeeping of `LIMIT/OFFSET`.
- `FOR UPDATE OF` target names render unqualified on PostgreSQL/MySQL
  (PostgreSQL rejects schema-qualified relation names in the `OF` list; verified
  against PostgreSQL 16) and as `"table"."column"` on Oracle, which rejects
  schema-qualified `OF` targets (`ORA-00904`; verified on Oracle 23ai).
- `SelectBuilder.Clone()` copies the new `lockOf` slice, so adding `OF` targets
  to a clone cannot leak into the original.

### Tests

- `locking_test.go`: `FETCH ... WITH TIES` (plain, with `OFFSET`, placeholder
  continuity), unsupported dialects, missing limit/order/lock-combination
  errors, all four lock modes, `OF` targets per dialect, alias/schema targets,
  Oracle `WAIT n`, and misuse errors.
- `clone_test.go`: `TestSelectCloneLockingAndTies` covers lock/`WITH TIES`
  independence and `lockOf` slice isolation.
- `features_test.go`: behavior cases for the five new features across all five
  dialects.

## [0.2.3] - 2026-12-21

Template reuse (`Clone`), `exec.StmtCache` and 100% Go language stats.

### Added

- **Builder cloning**: `Clone()` on `SelectBuilder`, `InsertBuilder`,
  `UpdateBuilder`, `DeleteBuilder`, `UnionBuilder`, `ValuesBuilder` and `CTE`
  returns an independent copy for template reuse (own clause slices, rows,
  upsert clause, joins, limits). Base queries stay unchanged; shared expression
  nodes remain configured-once values.
- **`exec.StmtCache`**: `exec.NewStmtCache(src)` wraps `*sql.DB`/`*sql.Conn`/
  `*sql.Tx` as a `Runner` + `RowQuerier` that prepares each distinct SQL text
  once and reuses the `*sql.Stmt`; `Close()` releases statements; exposes
  `ErrStmtCacheClosed` (Exec/Query), while QueryRow delegates to the source so
  prepare errors surface on Scan.
- **Docs**: `docs/roadmap.md` records the cross-language SQL-builder survey
  (go-sqlbuilder, squirrel, SQLAlchemy, Kysely/Knex, Diesel/sqlx, Ecto,
  HoneySQL, Doobie/Slick, SQLKit, sqlc/pgtyped, sqlglot, ...) and the ordered
  `0.2.4` → `0.4.0` handoff plan.

### Changed

- Site templates renamed `internal/site/templates/{index,catalog}.html` →
  `.tmpl` and `internal/site/site.go` embed paths updated: the repository now
  tracks **zero `.html` files** (generated pages are still `index.html` /
  `catalog.html` in `_site/`, ignored and never committed).
- `.gitattributes` marks `*.html`, `*.tmpl` and `*.sql` as
  `linguist-vendored`: generated/template HTML and the `catalog/harvest/*.sql`
  snapshot scripts (previously detected as PL/SQL) no longer count toward GitHub
  language statistics.

### Tests

- `clone_test.go` verifies builder/CTE clones are independent (select, joins,
  insert rows/upsert, update, delete, union).
- `exec/stmt_cache_test.go` verifies prepare deduplication, query helpers,
  close semantics and prepare-error propagation.
- `example_test.go` gains `ExampleSelectBuilder_Clone` (template reuse) and
  `docs/reference.md` gains a `StmtCache` usage snippet.

## [0.2.2] - 2026-12-21

Dialect expression DSL, helpers and documentation examples.

### Added

- **`Op(lhs, op, rhs)`**: `(lhs <op> rhs)` with a validated, code-constant
  operator token (rejects whitespace, quotes, semicolons, comment markers);
  non-Expr rhs bound as a parameter.
- **Portable regex**: `RegexMatch(v, pattern)` / `RegexNotMatch(v, pattern)`
  (`FeatureRegexMatch`: PG `~`/`!~`, MySQL/Oracle `REGEXP_LIKE`, SQLite
  unsupported); pattern bound.
- **Dialect helpers**:
  - `pg`: `JSONGet`, `JSONGetText`, `JSONGetIdx`, `JSONPathGet`,
    `JSONPathGetText`, `JSONContains`, `JSONPathExists` (`?`), `RegexMatch`,
    `RegexIMatch`, `RegexNotMatch`, `RegexNotIMatch`, `TextSearchMatch` (`@@`)
    with bound-argument casts (`::text`, `::text[]`, `::jsonb`, `::integer`,
    `::tsquery`).
  - `mysql`: `JSONExtract`, `JSONUnquote`, `JSONContains`, `JSONOverlaps`,
    `JSONSet`, `RegexpMatch`.
  - `sqlite`: `JSONExtract`, `JSONSet`, `JSONType`, `JSONValid`.
  - `oracle`: `RegexpLike`, `JSONValue`, `JSONQuery` (JSON path inlined as an
    Oracle string literal with `'` doubled because Oracle rejects bind paths
    with `ORA-40454`; path must be a code constant).
- Docs/examples: `docs/reference.md` dialect-expressions section,
  `docs/security.md` operator-token + Oracle literal-path boundary, landing-page
  template gains a 0.2.x examples section + `exec` Prepare/StructScan snippet,
  README gains 0.2.x examples + exec helpers, and runnable `Example*` functions
  added in root, `pg`, `mysql`, `sqlite`, `oracle` for pkg.go.dev; site/reference
  test-file lists include `types_extra_test.go` + `dialect_dsl_test.go`.

### Tests

- `dialect_dsl_test.go` covers `Op` validation, portable regex across dialects
  and every dialect helper golden SQL/args; `features_test.go` covers
  `FeatureRegexMatch` cells (README matrix regenerated). PG/MySQL generated
  operator SQL verified against real engines; Oracle JSON literal-path rule
  verified on 23ai (`ORA-40454` for bind paths).

## [0.2.1] - 2026-12-21

Nested-query fixes, the types slice and the full five-dialect type harvest.

### Added

- **Types**: new logical `SmallInt` and `Char(n)` types mapped across all five
  dialects. `NativeType` / `Cast` / `CastType` grammar now safely allows
  schema/domain qualifiers and array suffixes (`jsonb`, `text[]`,
  `numeric(10,2)[]`, `public.mood`, `timestamp(6) with time zone`).
  Dialect-specific type constants: `pg.JSONB`/`JSON`/`INET`/`TSVECTOR`/range
  types/`TextArray`..., `mysql.TINYINT`/`Uint32`/`LONGBLOB`/spatial types...,
  `sqlite.StrictInt`/`StrictAny`..., `oracle.TimestampWithTimeZone`/
  `IntervalDayToSecond`/`CLOB`.... Harvested type inventories added in
  `catalog/types/` for all five dialects: PostgreSQL 74, MySQL 41 (normalized
  help topics + `INFORMATION_SCHEMA.COLUMNS` + documented spatial types),
  SQLite 6 (static STRICT types), Oracle 12c+ 26 and Oracle 11g 24 (normalized
  `DBA_TAB_COLUMNS` scalar types + documented additions); with
  `catalog/harvest/*_types.sql`, `LoadTypes`, and `cmd/catalog` counts.
- **Nested queries**: `Scalar[T](q)` wraps a subquery as a typed `Value[T]` for
  projections, predicates/arithmetic, `UPDATE SET`, `INSERT VALUES` and
  `RETURNING` (correlated references use qualified outer fields); `Subquery(q,
  alias)` remains for `FROM`/`JOIN`.

### Fixed

- Subqueries inside `RETURNING` re-enable table qualification for their own
  columns and correlations (the outer `RETURNING` projection stays unqualified).
- `Exists`/`NotExists`/`InQuery`/`NotInQuery` reject nil subqueries with
  clear errors at `ToSQL` instead of panicking.

### Tests & docs

- `types_extra_test.go` covers the native-type grammar, `SmallInt`/`Char(n)`
  across dialects and dialect type constants; `internal/catalog` tests cover
  `LoadTypes` validation.
- `nested_test.go`: correlated scalar subqueries, 3-level paginated placeholder
  continuity (PG + Oracle 11g), CTE + subquery binds, set-op in `IN`,
  derived-table JOIN with typed alias, `EXISTS` in `CASE`, subquery in
  `RETURNING`, nil-subquery errors; `docs/reference.md` "Nested queries".
## [0.2.0] - 2026-12-21

Missing-SQL-feature pass for the core builder plus `exec` additions. No
intended breaking API changes (Oracle `EXCEPT` now correctly renders `MINUS`).

### Added - core

- **Schema-qualified identifiers**: `TIn(schema, name)`, `Table.InSchema`,
  `Table.Schema()`; columns qualify as `"schema"."table"."col"` (or the alias).
  DDL table arguments accept a single-dotted `schema.table` path (`CreateTable`,
  `DropTable`, `Truncate`, `AlterTable`, `CreateIndex.On`); `DropIndex` accepts
  `schema.index` on PG/SQLite/Oracle.
- **Tuple `IN`**: `Row(...).In(rows...)`, `NotIn`, `InQuery`, `NotInQuery` with
  row-width validation; empty lists render `1 = 0` / `1 = 1`; follows
  `FeatureRowValues` (PG/MySQL/SQLite; Oracle unsupported).
- **Pattern escapes**: `LikeEscape`, `NotLikeEscape`, `ILikeEscape`,
  `NotILikeEscape` emit a dialect-safe `ESCAPE '\'` (`'\\'` on MySQL) and
  `EscapeLike(input)` escapes `\`, `%`, `_`.
- **`IS UNKNOWN`**: `IsUnknown(Value[bool])`, `IsNotUnknown(Value[bool])`
  (`FeatureIsUnknown`: native PG/MySQL; emulated `IS NULL` / `IS NOT NULL` on
  SQLite/Oracle).
- **Conditional upsert**: `InsertBuilder.Where(...)` after
  `OnConflict(...).DoUpdate/DoUpdateSet` renders `DO UPDATE ... WHERE` on
  PG/SQLite and `MERGE ... WHEN MATCHED THEN UPDATE SET ... WHERE` on Oracle
  (`FeatureUpsertUpdateWhere`; MySQL unsupported). `Existing[T](col)` refers to
  the existing target row (qualified `"users"."col"` on PG/SQLite, `sqlb_t.col`
  on Oracle). `UpsertBuilder.OnConstraint(name)` adds
  `ON CONFLICT ON CONSTRAINT "name"` (PG only, `FeatureUpsertOnConstraint`).
- **Set operators**: `db.IntersectAll`, `db.ExceptAll` and chaining methods
  (`FeatureSetOpAll`: PG/MySQL). Oracle `EXCEPT` is emulated as `MINUS`
  (`FeatureExcept`).
- **Joins**: `InnerJoinUsing`, `LeftJoinUsing`, `RightJoinUsing`,
  `FullJoinUsing` (`USING (cols)`), and `NaturalJoin`, `NaturalLeftJoin`,
  `NaturalRightJoin`, `NaturalFullJoin`.
- **DDL constraints**: `CreateTableBuilder.PrimaryKey`, `Unique`,
  `ForeignKey(...).OnDelete/OnUpdate`, `Check` (with `ColumnBuilder.Table()` to
  chain after columns). Referential actions are whitelisted; dialect guards:
  `FeatureForeignKeyImplicitTarget` (MySQL requires referenced columns),
  `FeatureForeignKeyOnUpdate` and `FeatureForeignKeyDeleteExtended` (Oracle
  has no `ON UPDATE` and only `ON DELETE CASCADE` / `SET NULL`).
- **DDL guard**: `Check`, partial-index `Where` and `DefaultExpr` reject
  expressions that would bind parameters (`DDL expression cannot contain bound
  parameters`).
- **Index DDL**: `CreateIndex(...).IfNotExists()` (`FeatureCreateIndexIfNotExists`)
  and partial `.Where(...)` (`FeaturePartialIndex`) native on PG/SQLite; new
  `DropIndex(name).IfExists().On(table)` (`FeatureDropIndexIfExists`
  PG/SQLite; MySQL requires `.On(table)`).

### Added - exec

- **Prepared statements**: `exec.Prepare(ctx, p, stmt)` renders and prepares once
  and returns `*exec.Stmt` (`SQL()`, `Exec`, `Query`, `QueryRow`, `Close`), with
  `StmtAll[T]`, `StmtFetch`, `StmtQueryRowScan`.
- **Struct scanning**: `StructScan[T]` (usable as a `ScanFunc[T]`), `StructAll[T]`,
  `StructOne[T]`. Maps columns via `db:"col"` tags or case-insensitive field
  names; flattens embedded structs (including pointers), skips `db:"-"`, supports
  pointer and `sql.Scanner` fields for NULLs, and errors on unmapped columns.

### Fixed / review hardening

- Multi-condition conditional upsert `WHERE` renders `AND` (was comma-separated).
- Tuple `IN` rejects rows whose width differs from the left tuple;
  `RowValue.InQuery(nil)` returns a clear error.
- DDL bound-parameter guard (above) prevents emitting placeholders inside DDL.
- `Existing` ignores raw targets with placeholder args when qualifying.

### Tests & docs

- New `schema_test.go`, `enhancements_test.go`, `exec/prepare_scan_test.go`;
  `features_test.go` covers all 11 new feature cells (README matrix regenerated).
- `docs/reference.md` and `docs/security.md` updated for new APIs, raw-string
  sinks, referential-action whitelist and DDL restrictions.

## [0.1.1] - 2026-12-21

Security and render-path performance hardening for the core package. No
intended API breakage.

### Security

- Dialect-safe string literals for DDL `Default(string)` and MySQL/Oracle
  `StringAgg` separators: MySQL doubles backslashes as well as quotes (prevents
  the `\'` breakout under MySQL's default backslash-escape mode); NUL bytes are
  rejected on all dialects; `Default` rejects `NaN`/`±Inf` floats.
- `docs/security.md`: documented plain-string raw-SQL sinks in expression
  positions, inlined-literal rules, emulation repeated-render caveats, and the
  builder/expression concurrency contract. Fixed drift in `docs/reference.md`
  and the generated homepage.
- CI/Pages hardening: explicit workflow/job `permissions`, checkout
  `persist-credentials: false`, actions pinned to commit SHAs, job timeouts, and
  Pages deploy split into a read-only build job plus a deploy-only job that runs
  no repository code (OIDC/deploy token only on deploy).
- `internal/catalog`: trailing data after the catalog JSON object is rejected.

### Changed

- MySQL `IS [NOT] DISTINCT FROM` now renders `<=>` / `NOT (a <=> b)` instead of
  the duplicated NULL-check rewrite (single operand render and bind; more
  index-friendly).

### Performance

- Pagination-free `SELECT`/`UNION` renders directly without the temporary
  context, SQL string copy, or args-slice duplication; Oracle 12c/11g
  pagination returns early when no limit/offset is set.
- Identifiers and placeholders append directly into the render buffer (no
  intermediate string per identifier/bind on built-in dialects; custom `Dialect`
  implementations keep the `Quote`/`Placeholder` fallback).
- Function/keyword/cast/window names and `NativeType` are validated once at
  construction instead of on every render.
- `Raw` scans `?` in chunks with a no-placeholder fast path; render buffer is
  preallocated; args are pre-sized for multi-row `INSERT`, `IN (...)` lists and
  `VALUES`; Oracle `MERGE` target validation no longer allocates a map.
- Benchmarks added in `bench_test.go` (`go test -bench . -benchmem`). Sample:
  simple PG `SELECT` 4 allocs/op, paginated PG `SELECT` 14, 100-row PG `INSERT`
  8, 100-element `IN` 6, Oracle `MERGE` upsert (10 rows) 11.
- **Concurrency**: `ToSQL()` on a frozen builder is read-only and safe for
  concurrent use; builders and chainable expression methods mutate their
  receiver, so do not share them while configuring (documented in
  `docs/security.md`).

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

- `0.1.0` - catalog-complete core + `exec` as released.
- `0.1.x` - security and performance hardening (latest: `v0.1.1`).
- `0.2.0` - missing-SQL-feature pass + `exec` prepared statements and struct
  scanning (official).
- `0.2.x` - all post-0.2.0 core/SQL/`exec` changes, fixes and hardening
  accumulate here until core is complete. `0.2.1`: nested-query fixes + types
  slice + type inventories for all five dialects. `0.2.2`: dialect expression
  DSL, helpers and examples. `0.2.3`: builder `Clone()`, `exec.StmtCache` and
  100% Go language stats. `0.2.4`: pagination/locking extras (`WITH TIES`,
  `FOR UPDATE OF`, PG lock modes, Oracle `WAIT n`). `0.2.5`: named
  `WINDOW`/`EXCLUDE`/`IGNORE NULLS`/`RANGE` intervals, curated rank and
  aggregate functions, Pages examples page. `0.2.6`: `COLLATE`, `AT TIME ZONE`,
  `EXTRACT`, `INTERVAL` literals, bitwise operators, `Time`/`TimeTZ`/`Bit`/
  `Interval` types, partial-index upsert predicate. `0.2.7`: DDL depth (ALTER
  actions, views, sequences, CTAS/temporary/generated columns, expression/
  `DESC`/`INCLUDE` indexes, `INSERT IGNORE`/`REPLACE`) and full catalog
  coverage. `0.2.8`: named constraints, `AddColumn` options/IF NOT EXISTS,
  `DROP COLUMN IF EXISTS`, `DROP TABLE CASCADE`, MySQL constraint kinds,
  `NEXTVAL`/`CURRVAL`, index `USING`/`CONCURRENTLY`, `WITH CHECK OPTION`,
  schemas, CTE `SEARCH`/`CYCLE`, `SELECT INTO`; catalog 221/221. `0.2.9`:
  joins to `join.go`, conditions to `conditions.go`, DDL split, and two examples
  batches (42 per-dialect examples). `0.2.10`: final example layers (59
  per-dialect examples incl. `exec`), custom-dialect builder, and the
  SQLite/PostgreSQL/MySQL literal and multibyte hardening. `0.2.11` (final
  `0.2.x` maintenance) requires Go 1.27; no API changes. The `0.2.x` line is
  closed; `0.3.0` codegen (`cmd/squill-gen`) is next.
- `0.3.x` - codegen (`cmd/squill-gen`): `0.3.0` offline `squill-schema/1`
  JSON -> generated `Table`/`Field` constants plus `catalog/codegen` type maps;
  `0.3.1` PostgreSQL `-ddl`. Continuing per
  [`docs/codegen.md`](docs/codegen.md): `0.3.2` row structs, `0.3.3` `harvest`,
  `0.3.4` `-dsn` + public `squill/gen`, `0.3.5` remaining dialects, `0.3.6`
  hardening.
- `0.4.x` - pre-1.0 hardening and additive API (released: `v0.4.0` parameter
  budgets/chunking/conformance, `v0.4.1` `DB.Supports`/zero-value `ToSQL`,
  `v0.4.2` port-feedback additions/scoped fields/`Cast`/`Op`, `v0.4.3` typed
  output aliases, function matrix, typed DML assignments, checked columns and
  dialect-helper ownership, `v0.4.4` literal/raw SQL rendering (`ToRawSQL`),
  `v0.4.5` derived dialects/user-supplied function cells/factory-mixing
  errors). Next: `0.5.x` migrations, `0.6.0` SQL-first import/advisor
  (including static analysis / `squill-lint`), `0.7.0` dialect expansion. `exec`
  cannot be tagged independently: it is a package in the same module, so the
  module tag versions both.
