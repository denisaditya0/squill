# Handoff - schema migration completion + import foundation (candidate for `0.5.2`)

Status: **candidate** - planned as the third `0.5.x` slice after `v0.5.0`
(portability analysis) and `v0.5.1` (cross-dialect migration CLI). Scope is
**additive**: the
`squill-migrate` CLI gains schema diffing, a fuller migration safety pass,
completion of the TODO-marked management hooks and the Oracle schema story;
alongside it, the shared `squill/schema` parser, `squill/gen` codegen and the
core node surface gain the foundation the roadmap's SQL-first import
(`0.6.0`) needs to later transform raw SQL into squill builder calls, and
the `squill/exec` runner closes its known gaps (prepared statements in a
transaction, connection-scoped transactions, scoped savepoints).
No `Statement`/`Dialect`/core API breakage; the core rendering path is untouched.

## 1. Motivation

`v0.5.1` shipped the cross-dialect migration skeleton: `squill-migrate` parses
DDL / `squill-schema/1` JSON / `squill-harvest/1` TSV, generates one up/down
migration pair per table through the target dialect's `RenderType`, validates
duplicate names/versions and writes a manifest plus a report. What it does
**not** do today is close the gaps that make the tool useful for real schema
evolution:

- **No schema diffing.** Every table in the input is emitted as a fresh
  `create_<table>` migration. A migration tool that re-creates everything is
  only useful for greenfield moves; it cannot answer "what changed between the
  current schema and the target schema?" and generate an incremental
  `add_column` / `drop_table` / `rename_column`-style script.
- **Weak validation.** `CheckMigrations` is a placeholder loop over migrations.
  It does not check syntax drift, type compatibility, breakage of existing
  data (`NOT NULL` on a populated column), or dependency ordering (a foreign
  key to a not-yet-created table).
- **Unfinished management hooks.** `GetMigrationHistory` is a stub returning an
  empty slice; `MarkMigrationApplied` is a stub that prints and does nothing;
  `CheckMigrations` is a stub. The manifest exists but nothing consumes it
  against a real database.
- **Oracle schema story.** Oracle has no `CREATE SCHEMA`/`DROP SCHEMA`
  (`CreateSchema`/`DropSchema` return `*UnsupportedError`, and
  `idMSSQL`-style objects are absent entirely). There is no support for Oracle
  user/schema objects - synonyms, sequences, views-as-schema-objects - and the
  harvest/introspection path cannot round-trip a real Oracle schema back into
  generated migrations.
- **No schema analysis.** The generated report is a flat list of migrations;
  nothing reports dependency order, risky operations, or coverage of the input
  schema.

Two more forces pull this slice together:

- **The SQL-import direction needs a foundation.** The roadmap plans SQL-first
  import/advisor for `0.6.0`: parse raw SQL/DDL into a squill AST and, beyond
  analysis, emit Go code that rebuilds statements with squill builders - the
  inverse of `ToSQL`. That direction pays for the same shared parser, generator
  and core node surface that migration diffing needs today. Bundling the
  parser/codegen/core foundation into `0.5.2` means `0.6.0` starts from a
  round-trip-tested DDL parser and an enriched schema model instead of a blank
  sheet.
- **Diffing and safety only go as far as the model does.** Schema-to-schema
  diffing compares full-schema documents, but a `-from`/`-to` pair authored
  as DDL with `ALTER TABLE ... ADD/DROP/ALTER COLUMN` needs the parser to
  apply those mutations to build the current state; and migration safety
  checks cannot reason about CHECK constraints or indexes until the parser
  captures them.

## 2. Scope

### 2.1 Schema diffing (`-from` / `-to`)

- New flags: `-from` (current schema) and `-to` (desired schema), each
  accepting the same input shapes as `-input`. Either `-input` (single schema,
  legacy `create_*` behaviour, unchanged) or both `-from`/`-to` (diff mode).
- Dialect axes stay as today: both schemas are parsed in the `-source`
  dialect (a cross-dialect from/to pair is legal, e.g. PostgreSQL `-from`
  against SQLite `-to`); rendering always goes through `-target`. Diff mode
  does not create a second dialect axis.
- Diff is computed in the shared `squill/schema` package (shared with codegen
  via the same model and parsers). `Schema` gains a `Diff(other) ([]Change, error)`
  method returning typed changes: `AddTable`, `DropTable`, `AddColumn`,
  `DropColumn`, `RenameColumn`, `AlterColumnType`, `ModifyNullability`,
  `AddPrimaryKey`, `DropPrimaryKey`, `AddUnique`, `DropUnique`, `AddForeignKey`,
  `DropForeignKey`. A rename is reported as an explicit `RenameColumn` only
  when it is provable (e.g. from a `-ddl` `ALTER ... RENAME` input);
  otherwise the diff emits an `AddColumn` + `DropColumn` pair - renames are
  never guessed.
- Each change renders as a typed migration script (`add_column_<table>.up.sql`
  / `.down.sql`) through the **target** dialect's rendering path. Identifier
  quoting and type rendering go through the dialect, never through string
  concatenation of untrusted names.
- Type compatibility is a first-class check: narrowing a column type or
  dropping a populated column is reported as a risky change unless the caller
  passes `-allow-risky`, never silently rendered. Compatibility resolves
  through the existing `catalog/codegen/<dialect>.json` type mapping plus a
  widening/narrowing matrix in `squill/schema`; unknown types fail closed.

### 2.2 Migration safety checks

Replace the `CheckMigrations` stub with real checks:

- Duplicate migration names / versions (already present).
- Type-compatibility matrix per dialect (the `catalog/codegen/<dialect>.json`
  mapping plus a widening/narrowing matrix in `squill/schema`): widening is
  safe, narrowing is guarded, unknown types fail closed.
- Dependency ordering: foreign keys must reference already-created tables in
  the same migration; a `create_<child>` migration depending on a
  not-yet-created parent is reported.
- `NOT NULL` additions on existing tables are flagged (data may not satisfy
  the new constraint) and emit `NULL`-safe up/down or are rejected with a
  clear message.
- `DEFAULT` drops/changes and column type changes on populated tables are
  reported as risky, not silently rendered.

### 2.3 Finish the management hooks

- `GetMigrationHistory(engine)` reads `migrations.json` and returns the
  applied list. History stays **manifest-only**: `squill-migrate` is a script
  generator that never links a `database/sql` driver (matching 0.5.1 and
  §4), so no DB query is invented here. A live-history tool would be a
  separate driver-linking module, out of scope for this slice.
- `MarkMigrationApplied` records a version as applied in the manifest
  (`migrations.json` gains an `applied: bool` per entry), so the tool can be
  re-run to resume rather than duplicate work. Re-runs preserve the applied
  set: the existing manifest is read before the new one is written, and
  already-applied entries are never re-emitted as pending.
- `CheckMigrations` becomes a real validation pass, not a placeholder.

### 2.4 Schema analysis and report

- The report - written unconditionally as `migration-report.txt` next to the
  manifest, same location and behaviour as today - gains: tables/columns
  added and dropped, dependency graph of tables, high-risk operations
  (narrowing, drops), and unmapped types (fail-closed, never guessed).

### 2.5 Oracle schema story

- Document the Oracle reality: schemas are users, not a namespace. The
  `CreateSchema`/`DropSchema` builders stay fail-closed. Harvest/introspection
  already works; what is missing is the round-trip story for Oracle-specific
  objects in `squill-migrate`.
- Non-goal for this slice: introducing an Oracle `CREATE SCHEMA` emulation.
  Instead: a schema-aware `-schema` filter for Oracle (already exists for
  harvest) and a documented, fail-closed note for the absence of
  CREATE/DROP SCHEMA in the report.
- Add Oracle-specific changes to the diff: no schema namespace to rename;
  table-level changes only (which already work). Document this in the
  migration report as a deliberate non-change.

### 2.6 Parser enhancements (`squill/schema`)

The DDL parser today reads `CREATE TABLE` (columns, PK/unique/FK constraints,
generated columns, table options) plus `ALTER TABLE ADD COLUMN`; `DROP TABLE`
is ignored; in-table `KEY/INDEX/FULLTEXT/SPATIAL` elements and `CHECK`
constraints are parsed then discarded, `EXCLUDE` fails closed, standalone
`CREATE INDEX`/`CREATE SEQUENCE` statements are skipped, and
`CREATE VIEW`/`TYPE`/`FUNCTION`/`TRIGGER` etc. fail closed. Close the shapes
both diff mode and the future import module need:

- **ALTER TABLE breadth.** Today only `ADD COLUMN` is parsed. Add
  `DROP COLUMN` (with `CASCADE`/`RESTRICT`), `ALTER COLUMN ... TYPE`,
  `SET/DROP DEFAULT`, `SET/DROP NOT NULL`, and `RENAME COLUMN` /
  `RENAME TO` (dialect cells for what each engine allows). These serve
  `-from`/`-to` pairs authored as DDL - ALTER statements mutate the parsed
  state into the current schema (which is also where a rename becomes
  provable, §2.1) - and the statement-level round-trip below; the JSON/TSV
  model already carries the state the mutations produce.
- **Capture CHECK constraints and indexes.** The parser already *sees*
  `CHECK (...)` and `KEY/INDEX/FULLTEXT/SPATIAL` but drops them. Extend the
  `schema.Table` model with `Checks` (expression text, fail-closed on
  parse) and `Indexes` (columns, `UNIQUE`, `USING`, expression items) so
  migration reports, safety checks and the future advisor can reason about
  them, and so a round-trip does not silently lose them.
- **Round-trip determinism.** Parse -> render -> parse is byte-identical for
  the supported DDL subset per dialect (golden tests, incl. type text
  normalization like `numeric(12,2)`). This is the property SQL import
  (`0.6.0`) and diffing both lean on.
- **Tokenizer/AST sharing.** The lexer and statement-skipping machinery stay
  in `squill/schema` so the `0.6.0` import module reuses them instead of
  forking a second parser. No SQL parsing moves into core.

### 2.7 Codegen enhancements (`squill/gen` + `cmd/squill-gen`)

- **Enriched emission.** Generated output keeps `NewTable`/`NewField[T]`
  (unchanged) and additionally emits the new model data (constraints,
  indexes, CHECKs) as generated constants. Consumers are the `0.6.0` import
  module and tooling such as the later row-copy slice (roadmap "remaining
  `0.5.x`"); schema diffing itself works on the model and does not consume
  generated code. `-rows` row-struct output is unchanged. This deliberately
  supersedes the `docs/codegen.md` non-goal "No index/constraint
  re-emission": emission is limited to generated constants consumed by
  tooling; DDL authoring stays out of scope (codegen.md is updated in this
  slice).
- **Generated-column and identity fidelity.** Verify `Identity` and
  `GENERATED ... AS (...)` columns round-trip through `-json`/`-ddl`/`-dsn`
  with the SQLType text the engine reports, and that `Field[T]` typing never
  guesses an identity column's Go type.
- **Determinism gates stay.** `Generate` remains pure; regenerating against
  the same input is a byte-identical no-op; fail-closed on anything the
  model cannot express.

### 2.8 Core enhancements (node surface for import/generated code)

- **Gap analysis only.** Walk the roadmap's safe-import subset
  (SELECT/INSERT/UPDATE/DELETE + DDL shapes the parser now covers) against
  the existing node surface. Any construct the transform needs that has no
  node lands as an **additive** node per `docs/adding-a-node.md`, with a
  Feature cell for every dialect and `SupportNone`/`SupportEmulated` cells
  where engines differ - never a dialect-name check, never a `Raw` fallback
  that interpolates values.
- **No parser, no transform in core.** Core stays zero-dependency and
  render-only; parsing and SQL->builder emission belong to the `0.6.0`
  separate module. This slice only closes the node gaps the gap analysis
  finds.

### 2.9 Follow-on: SQL -> squill builder transform (`0.6.0`)

Not implemented in `0.5.2`. This slice prepares it; the transform ships with
the `0.6.0` SQL-first import module:

- Parse raw SQL (safe subset) into a squill AST, then emit Go code that
  rebuilds the statement with squill builders (`db.Select(...).From(...)`) -
  the inverse of `ToSQL`. Round-trip property: `ToSQL(build(parse(SQL)))`
  equals normalized input SQL; anything outside the subset fails closed with
  a positioned diagnostic, never a silent approximation.
- The parser/tokenizer from §2.6, the enriched schema model, the codegen
  emitter from §2.7 and the node-gap results from §2.8 are the inputs
  `0.6.0` builds on.

### 2.10 SQL runner (`squill/exec`) gaps

`squill/exec` (optional, stdlib-only, the only home for transaction control
per AGENTS.md) currently covers:

- **Transactions** - `WithTx`/`WithTxOptions` (commit on nil, rollback on
  error/panic with `sql.ErrTxDone` tolerated) and a `Tx` wrapper exposing
  `Exec`/`Query`/`QueryRow` for squill statements; `Savepoint`/`RollbackTo`
  with identifier validation (savepoints stay on the stack after `ROLLBACK TO`).
- **Execution** - `Exec`/`Query`/`QueryRow` over `Runner`/`RowQuerier`.
- **Fetch/streaming** - `All[T]`, `Fetch`, `QueryRowScan`.
- **Scan** - `StructScan`/`StructAll`/`StructOne`: reflect-based `db`-tag
  matching, embedded-struct flattening, per-type column->field plan cache.
- **Prepare** - `Preparer`/`Prepare`/`Stmt` (rendered once, concurrent-safe,
  `SQL()`/`Exec`/`Query`/`QueryRow`/`Close`) plus `StmtAll`/`StmtFetch`/
  `StmtQueryRowScan`.
- **Batch** - `ExecBatch` (sequential, first-error index) and `Tx.ExecBatch`.

Flow: `squill.Statement` -> `ToSQL` -> `Runner.ExecContext`/`QueryContext`;
prepared/scanning/streaming variants bind args at prepare/run.

Gaps (candidates to fix, all in `squill/exec`; no core changes, no new deps):

1. **No prepared statements inside a transaction.** `Preparer` requires
   `PrepareContext`, but `*sql.Tx` only has `Prepare`, so `Prepare` works
   with `*sql.DB`/`*sql.Conn` but cannot target `*sql.Tx`.
2. **`WithTx` only takes `*sql.DB`.** No helper for a dedicated `*sql.Conn`
   transaction (matters for sessions, temp tables, `SET LOCAL`, advisory
   locks).
3. **No savepoint lifecycle helpers.** No `Release`, no block-scoped
   `WithSavepoint(fn)`, and no nested-transaction-via-savepoint helper;
   nesting `WithTx` starts a *new* transaction, not a savepoint.
4. **`Tx` is a concrete wrapper, not an interface** - cannot swap/mock in
   tests (low priority).
5. **Minor:** no `LastInsertId`/`RowsAffected` convenience wrappers;
   `ExecBatch` intentionally does not split by bind budget (callers use
   `Chunked`).

Proposed fixes (additive, stdlib-only, in `squill/exec`):

- a Tx prepare path (allow `*sql.Tx` via its `Prepare`, or a `PrepareTx`/
  `Preparer` that includes it);
- a connection-scoped transaction helper (`WithConnTx`) or generalizing the
  helper to accept `*sql.Conn`;
- a scoped savepoint helper (`WithSavepoint` + `Release`) and a documented
  nested-tx-via-savepoint pattern;
- optional `Tx` interface for testability.

## 3. Decisions

- Diff lives in the `squill/schema` package (shared with codegen), not in
  `cmd/squill-migrate`. Typed change structs, not rendered strings.
- Diff never silently rewrites SQL. Any change that cannot be represented
  safely in the target dialect fails closed with a clear diagnostic.
- Risk is opt-in: `-allow-risky` is explicit and reported in the report.
- The single-input (greenfield) path is unchanged and remains the default;
  diff mode is strictly opt-in via `-from` / `-to`.
- No new dependencies; core stays zero-dependency. The diff engine is pure
  `schema`-package code.
- The parser stays in `squill/schema` (shared with codegen and migrations);
  the SQL->builder emitter is a separate module (`0.6.0`), never core.
- Diff mode keeps today's dialect axes: `-source` parses both schemas,
  `-target` renders every change; there is no second dialect axis.
- The manifest is the single source of applied state; re-runs read the
  existing manifest before writing, so `applied` survives regeneration.
- Every parse/emit boundary fails closed: unrecognized statements, types or
  constraints are errors with source positions, never silent skips.
- The `0.5.2` slice is additive across all four areas (migrations, parser,
  codegen, core); no signature changes, no new dependencies.
- The `squill/exec` gap fixes are additive, stdlib-only and live entirely in
  `exec`; core and `Statement`/`Dialect` are unchanged.

## Appendix: Current structure and flow

```
squill (root, zero-dep core)
├── dialect.go / features.go / context.go   render pipeline: ctx, c.write/ident/bind, featureSupport
├── select.go / dml.go / ddl.go / create.go / alter.go / index.go / …   typed builders
├── expr.go                                  Table, Col, Field[T], Raw/RawSQL (constants only)
├── exec/                                    database/sql runner (core + stdlib only)
├── pg/ mysql/ sqlite/ oracle/              dialect-bound shortcuts
│
├── schema/   ← THE shared pivot (stdlib only)
│   ├── schema.go       Schema / Namespace / Table / Column / ForeignKey / Filter / Validate
│   ├── ddl.go + ddl_lex.go   ParseDDL  (DDL text → Schema)
│   └── schema_json.go / harvest_tsv.go    ParseSchemaDocument (squill-schema/1 JSON, squill-harvest/1 TSV)
│
├── gen/       ← consumer A (codegen)
│   ├── gen.go / names.go / typemap.go / write.go
│   ├── typemap: catalog/codegen/<dialect>.json (data-driven type map)
│   └── introspect.go   (-dsn, driver linked by caller)
│
├── cmd/squill-gen         thin CLI around gen
├── cmd/squill-migrate     ← consumer B (migrations)
│   ├── main.go            flag orchestration
│   ├── schema_input.go    loadSchema: .sql/.ddl → ParseDDL, else → ParseSchemaDocument
│   ├── ddl_generator.go   Schema → per-table up/down Migration pairs
│   └── migrations.go      ValidateMigrations, CheckMigrations (stub), manifest, report
└── cmd/catalog, cmd/site, cmd/sqlcorpus, cmd/conformance, internal/*

```

### Current flow

```
            ┌─────────────── INPUTS ───────────────┐
            │ DDL text (.sql/.ddl)                 │
            │ squill-schema/1 JSON                 │──→ schema.ParseDDL /
            │ squill-harvest/1 TSV                 │    ParseSchemaDocument
            │ live DB (-dsn, gen only, driver)     │──→ gen.Introspector
            └───────────────┬──────────────────────┘
                             ▼
                  schema.Schema  (+ Validate)
                             │
            ┌────────────────┼────────────────┐
            ▼                                 ▼
     CONSUMER A: gen                    CONSUMER B: squill-migrate
     Generate(s, cfg)                    DDLGenerator.GenerateDDL(s)
     → NewTable/NewField[T]              per table:
     → row structs (-rows)                 sourceTypeToType (HARD-CODED switch)
     → atomic WriteFiles                    → squill.Type → targetDialect.RenderType
     (byte-identical determinism)           → hand-rolled CREATE TABLE via Quote
                                            → identity via FeatureIdentity cell
                                            → FK actions allowlisted
                                          ValidateMigrations → CheckMigrations (stub)
                                          WriteMigrations (per-engine dirs)
                                          CreateMigrationManifest (fresh overwrite)
                                          GenerateMigrationReport
```

### Structural decisions

1. **Type-mapping duplication**
   - `gen` resolves SQL types via the data-driven `catalog/codegen/<dialect>.json` maps
   - `squill-migrate` uses its own hard-coded `sourceTypeToType` switch
   - **Decision**: consolidate migrate onto the catalog maps + a shared resolver in `squill/schema`

2. **Dual DDL-render paths**
   - Core has `CreateTableBuilder` (via the `ctx` pipeline)
   - `squill-migrate` renders DDL by hand with `strings.Builder` + `Quote` + `RenderType`
   - **Decision**: bridge `schema.Table` → `CreateTableBuilder` (or document the split deliberately)

3. **One-shot/greenfield flow**
   - Input → full `CREATE` set → manifest (overwritten fresh, no `applied` state)
   - **Decision**: insert diff stage between `loadSchema` and generation (`-from`/`-to` → `schema.Diff` → change scripts)

## 4. Non-goals

- Data migration (row copying). 0.5.1 already documents this as out of scope;
  keep it out.
- Emulating `CREATE SCHEMA` for Oracle, or a universal schema-namespace
  emulation.
- ORM/result-mapping or reflection-based introspection.
- Execution of migrations against a live database (the tool generates scripts;
  applying them stays with the caller, matching 0.5.1).
- No SQL parsing or statement transform inside core.
- No cross-dialect SQL transpiler; SQL->builder emission only covers the
  documented safe subset (that is the `0.6.0` module).
- No transaction-control nodes in core; `squill/exec` remains the only home
  for BEGIN/COMMIT (unchanged from AGENTS.md), and runner fixes add no
  dependencies.

## 5. Acceptance

- `squill/schema` gains `Diff` + typed changes + tests for every change kind
  (add/drop/rename/alter/modify-nullability/key/foreign-key changes, per
  dialect type mapping).
- `squill-migrate` diff mode generates migration pairs that apply against a
  real target (PostgreSQL/MySQL/SQLite/Oracle) with engine CLIs in CI; a
  cross-dialect from/to pair (e.g. PostgreSQL `-from` against SQLite `-to`)
  renders through `-target` and is covered by a dedicated test.
- `-allow-risky` gate works and is documented; risky changes are reported
  and never applied silently.
- The type-compatibility matrix (catalog type map + `squill/schema` matrix)
  is tested per dialect: widening passes, narrowing requires
  `-allow-risky`, unknown types fail closed.
- `CheckMigrations` performs real validation (duplicate names/versions,
  type compatibility, dependency ordering, NOT NULL-on-populated-column).
- `GetMigrationHistory` reads the manifest (and `migrations.json` gains
  `applied`); `MarkMigrationApplied` updates the manifest; a re-run
  preserves the applied set (already-applied entries are not re-emitted).
- The report emits a table-level dependency graph, added/dropped columns,
  risky-operation list and unmapped types (fail-closed).
- Oracle: documented non-change for schema namespace; harvest/introspection
  round-trips through diff mode; report notes the absence explicitly.
- Parser: ALTER breadth covered by per-dialect tests; CHECK/index capture
  round-trips through `-json`/`-ddl`/`-dsn`; parse->render->parse golden
  tests green per dialect.
- Codegen: enriched model emission deterministic; identity/generated-column
  fidelity verified; existing `-json`/`-ddl`/`-rows` output stays
  byte-identical except for the additive fields.
- Core: gap-analysis list committed; any new nodes have full Feature cells
  and cross-dialect behavior tests; no `fmt.Sprintf` SQL, no new deps.
- `squill/exec` runner fixes (additive, stdlib-only): a prepare path
  covering `*sql.Tx`, a connection-scoped transaction helper, scoped
  savepoint helpers (`WithSavepoint`/`Release`), and a documented
  nested-tx-via-savepoint pattern - each with transaction/scoping tests and
  existing runner tests staying green.
- Existing greenfield (single-input) tests and all current CLI tests stay
  green.
- `docs/reference.md`, `docs/security.md` (if a new SQL-text sink is added),
  `docs/codegen.md` (parser/model/emitter changes), README, `CHANGELOG`
  updated.
- `gofmt -l .`, `go vet ./...`, `go test ./... -count=1`, coverage floors,
  catalog 230/230, support-matrix sync green.
