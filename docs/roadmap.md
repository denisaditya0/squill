# Roadmap and cross-language SQL-builder survey

This document records the survey of SQL query builders across languages that
informed the `0.2.x` core-completion slices, and the ordered handoff plan:
`0.3.x` codegen, `0.4.x` pre-1.0 hardening + conformance (`0.4.5` shipped in
`v0.4.5`; `squill-lint` is with the `0.6.0` advisor), `0.5.x` migration tools.
Each release candidate is prepared on `main` and handed off for explicit
approval before a tag is pushed.

## Cross-language survey (snapshot 2026-12-21)

Already studied in depth: **jOOQ** (Java) and **SeaQuery** (Rust).

| Language | Tools surveyed | Ideas relevant to squill |
|---|---|---|
| Go | `huandu/go-sqlbuilder`, `Masterminds/squirrel` | `Clone()` template builders; `StmtCache` prepared-statement cache; flavor config (`DefineFlavor`/`Derive`); `Struct` tag-driven queries/scan addresses; `sql.Named` support; interpolation with a lexical scanner + legacy-multibyte hardening; squirrel value-builder style and `RunWith`/`StmtCache` |
| Java / JVM | QueryDSL, JPA Criteria, MyBatis dynamic SQL, Jdbi, Apache Calcite, Exposed/Doobie/Quill/Slick (Kotlin/Scala) | generated query types; fluent `DSLContext` render-dialect switching; visitor/compiler separation; jOOQ `RenderContext`/settings; MyBatis `<if>` dynamic SQL (similar to squill `nil`-skipping combinators); Doobie/Slick macro-checked SQL; Calcite relational algebra |
| Rust | Diesel, `sqlx`, cornucopia, sea-orm | schema macros/type-level columns; `QueryFragment`/backend trait with `supports_*` backend flags; offline/compile-time checked SQL; `COPY` bulk paths; `OnConflict` filter, `RETURNING` |
| JS/TS | Knex, Kysely, Drizzle, Prisma, Slonik, TypeORM QueryBuilder, pgtyped, SafeQL | immutable/type-level query builders (Kysely); SQL template tags with identifier/value helpers (Slonik `sql` tag); per-dialect QueryCompiler (Knex); schema builder + migrations; SQL-first type generation (pgtyped); compile-time SQL linting (SafeQL) |
| Python | SQLAlchemy Core, `pypika`, `sqlglot`, aiosql | `ClauseElement` + per-dialect compiler visitor; dialect `supports_*` flags; baked/compiled query caches; multi-dialect parser/transpiler and optimizer (sqlglot); SQL-file-first generation (aiosql) |
| Ruby | Arel / ActiveRecord, Sequel | AST visitors with adapter-specific `to_sql`/bind collectors; dataset DSL with SQL expression objects; type casting per database |
| PHP | Doctrine QueryBuilder, Laravel Query Builder, Laminas\Db | grammar classes per database (`wrap`, `compile*`); expression objects |
| C#/.NET | EF Core/LINQ expression trees, Dapper.SqlBuilder, SqlKata, ServiceStack OrmLite, RepoDb | compiler over query objects; SQL Server-friendly paging; provider abstraction; typed table/column mapping |
| Elixir | Ecto.Query | macro-built composable query DSL; schema + changeset separation; preload/assoc design to avoid in a non-ORM |
| Clojure | HoneySQL, next.jdbc | data-driven query maps (`{:select [:a] :from [:t] :where [:= :a 1]}`) with configurable dialect/quoting; separates identifiers/values/raw clearly |
| Haskell | Esqueleto, Opaleye, Beam | strong typed DSL and compile-time query validation; monadic composition |
| Swift | SQLKit / Vapor Fluent, GRDB | typed `SQLQueryString` interpolation with explicit `ident`/`bind` slots; record/query-interface type safety |
| C++ | sqlpp11, sqlite_orm | typed column templates; compile-time query checks |
| Perl | SQL::Abstract | declarative hash → SQL compiler with named operators |
| SQL-first tools | sqlc, pggen, pgtyped, sqlx, Diesel CLI, sqlglot | parsing SQL/DDL and DB catalogs to emit typed schema/row code; type inference from server metadata; migration generation |

### Takeaways adopted or planned

1. **Template reuse / concurrency**: go-sqlbuilder `Clone()`, Kysely immutable
   builders, Squirrel value builders → squill `Clone()` on query/CTE builders
   (`0.2.3`).
2. **Prepared statement reuse**: Squirrel `StmtCache`, Jdbi statement cache →
   `exec.StmtCache` (`0.2.3`).
3. **Schema-first codegen**: jOOQ/Diesel/Kysely/pgtyped/sqlc/pggen validate the
   `0.3.0` direction: generate `Table`/`Field` schema + row structs from DSN
   catalogs or offline DDL, using `catalog/types/*.json` for type mapping.
4. **Type-level / compile-time checks**: Go cannot match Diesel/Ecto macros, so
   codegen + `go/types`-checked generated schema + generic `Field[T]` is the
   closest fit; fuzz/property tests cover AST invariants.
5. **Dialect configurability**: SQLAlchemy/Arel grammar visitors and
   go-sqlbuilder `FlavorConfig` suggest a lighter public custom-dialect helper
   over `features.go` (`0.2.x` follow-up; `Dialect` interface stays).
6. **Interpolation for non-`database/sql` drivers** (go-sqlbuilder
   `Interpolate`, SQLKit/Doobie tags): **deferred**, not planned for `0.4.0`.
   squill binds values by default and the inline-literal writer deliberately
   fails closed (NUL, PostgreSQL backslash, MySQL non-ASCII), so a general
   interpolator either refuses real-world text or needs a new charset-safe hex
   literal path — new security surface for an offline-only convenience. A
   consumer that needs literal SQL today can keep a local interpolator; if it
   ever ships it must be a **`ctx` render mode** (the dialect that rendered the
   statement is the only one that can quote its args) and must error when the
   statement came from a different dialect, never silently emit wrong literals.
   A concrete security-gated candidate capturing this shape is
   [`handoff-literal-sql.md`](handoff-literal-sql.md) (`0.4.4`).
7. **Struct helpers**: go-sqlbuilder `Struct`, Dapper/SqlKata helpers →
   `exec.StructScan` today; struct→SQL builders arrive with `0.3.0` codegen
   (squill stays non-ORM: no relations/lazy loading/identity map/sessions).
8. **Security hardening**: review/borrow legacy MySQL multibyte charset
   identifier/backslash hardening and keep pure-bind/constant-only rules.
9. **SQL-first input**: `sqlglot`/`sqlc` style DDL/SQL parsing could support
   codegen's offline mode and later migrations.
10. **Migrations** (Knex/Diesel/Ecto/Flyway): squill renders DDL now; migration
    planning/execution is `0.5.x` territory (moved from `0.4.0` so `0.4.0` can
    carry the pre-1.0 API breaks).

## jOOQ / SeaQuery cross-check (before `0.2.10`)

The original survey studied both in depth; this reconciliation makes the
coverage auditable before tagging `0.2.10`:

| Area | jOOQ | SeaQuery | squill 0.2.10 |
|---|---|---|---|
| Render for another dialect | `DSLContext`/`DSL.using` + `render` | `Query::to_string(backend)` | **not yet** — `0.5.0` portability/retargeting |
| Recursive CTE, `MATERIALIZED`, `SEARCH`/`CYCLE` | ✅ | recursive ✅; no SEARCH/CYCLE | ✅ all (`CYCLE ... USING` PG-only) |
| CTE columns / clone | ✅ | ✅ | ✅ |
| Row values, `ANY`/`ALL`/`SOME`, `IN (subquery)` | ✅ | ✅ | ✅ |
| Window functions, named `WINDOW`, `EXCLUDE`, `IGNORE/RESPECT NULLS`, interval frames | ✅ | ✅ frames; named/ignore partial | ✅ |
| Locking: `FOR UPDATE OF`, `SKIP LOCKED`, `NOWAIT`, Oracle `WAIT n` | ✅ | ✅ | ✅ |
| Upsert: conflict target/filter/do nothing/update, `ON CONSTRAINT`, MySQL mods, Oracle `MERGE` | ✅ | ✅ conflict filter | ✅ |
| DDL depth: ALTER, views, sequences, schemas, index expression/`DESC`/`INCLUDE`/`USING`/`CONCURRENTLY` | ✅ | ✅ builders | ✅ |
| CTAS, temporary and generated columns | ✅ | partial | ✅ |
| Standalone `MERGE` statement | ✅ | ✗ | only as Oracle upsert emulation; not exposed standalone — later |
| Insert modifiers (`IGNORE`/`REPLACE`), `RETURNING` | ✅ | ✅ returning | ✅ |
| JSON construction (`JSON_OBJECT`/`JSON_ARRAY`/`JSON_TABLE`) | ✅ | backend JSON funcs, not construction | **partial** (dialect helpers, `JSONAgg`) — later |
| `MULTISET` / nested records / implicit joins / path navigation | ✅ | ✗ | **out of scope** (non-ORM; result mapping) |
| Diagnostics/listeners/logging | ✅ | ✗ | **out of scope** |
| Plain SQL templating (named params) | ✅ | `cust`/raw | `?`/`??` raw only, constant-only by design |
| Batch / prepared cache | ✅ | ✗ | `exec.ExecBatch`, `exec.StmtCache` |
| Codegen / migrations | ✅ codegen, Flyway | sea-orm-migration | `0.3.0` / `0.5.0` |
| Dialect-specific `PIVOT`/`MATCH_RECOGNIZE`/`CONNECT BY`/`QUALIFY` | ✅ | partial/✗ | out; optional later via dialect expansion |

Conclusion: no missing `0.2.x` item. The only direct design gap is render
retargeting, which is `0.5.0` territory (the new custom-dialect builder makes
the mechanics explicit); the remaining differences are deliberate non-goals
(ORM/result-mapping, diagnostics) or optional dialect expansions.

## Version handoff plan (`0.2.x` before codegen)

Current published: `v0.2.11` - the `0.2.x` line is closed. Next: `0.3.0` codegen
(see Handoff below and [`codegen.md`](codegen.md)). Each candidate is prepared
on `main` and handed off for explicit approval before its tag is pushed.

| Version | Scope (candidate handed off on `main` first) | Status |
|---|---|---|
| `0.2.3` | `Clone()` on `SelectBuilder`/`InsertBuilder`/`UpdateBuilder`/`DeleteBuilder`/`UnionBuilder`/`ValuesBuilder`/`CTE`; `exec.StmtCache` prepared-statement cache; zero tracked `.html` (templates `.tmpl`) + `linguist-vendored` templates/SQL for 100% Go stats; docs/roadmap + examples test list | released (`v0.2.3`) |
| `0.2.4` | Pagination & locking extras: `FETCH FIRST n ROWS WITH TIES` (PG/Oracle 12c+), `FOR UPDATE OF ...`, `FOR NO KEY UPDATE`/`FOR KEY SHARE` (PG), Oracle `WAIT n`; matrix features + tests | released (`v0.2.4`; verified against PostgreSQL 16, MySQL 8.4, Oracle 23ai/11g) |
| `0.2.5` | Window/aggregate extras: named `WINDOW w AS (...)`, frame `EXCLUDE`, `RESPECT/IGNORE NULLS`, `RANGE` interval bounds; curated `CUME_DIST`, `PERCENT_RANK`, `NTH_VALUE`, `ARRAY_AGG`, `JSON_AGG`, `BOOL_AND`/`BOOL_OR`, `GROUPING` | released (`v0.2.5`; verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40, Oracle 23ai/11g) |
| `0.2.6` | Expressions & types: `COLLATE`, `AT TIME ZONE` (PG), `EXTRACT(field FROM ...)`, `INTERVAL` literals, unary minus/bitwise ops; `Time`/`TimeTZ`/`Bit(n)`/`Interval` via dialect-specific helpers where portable mapping is unsafe; `ANY(array)`/array operators; `ON CONFLICT` partial-index predicate for PG | released (`v0.2.6`; verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40, Oracle 23ai/11g) |
| `0.2.7` | DDL depth: `ALTER TABLE` modify column type/default/nullability, add/drop constraint, rename table; `CREATE/DROP VIEW` (`OR REPLACE` dialects), `CREATE/DROP SEQUENCE`, `CREATE TABLE AS SELECT`, generated/temp columns; index expressions/`DESC`/`INCLUDE`; MySQL `INSERT IGNORE`/`REPLACE`; catalog coverage for the 0.2.3–0.2.7 surface (209/218, 9 planned) | released (`v0.2.7`; verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40, Oracle 23ai/11g) |
| `0.2.8` | **DDL completion + CTE/SELECT extras**: the 9 planned catalog forms (named constraints in `CREATE TABLE`, `AddColumn` NOT NULL/DEFAULT/IF NOT EXISTS, `DROP COLUMN IF EXISTS`, MySQL `DROP CHECK`/`DROP FOREIGN KEY`/`DROP INDEX`, `DROP TABLE CASCADE/RESTRICT`, `NEXTVAL`/`CURRVAL`, index `USING`/`CONCURRENTLY`, `WITH CHECK OPTION`, `CREATE/DROP SCHEMA`); CTE `SEARCH`/`CYCLE` (`CYCLE ... USING` on PG), `SELECT ... INTO`; catalog now 221/221 | released (`v0.2.8`; verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40, Oracle 23ai/11g) |
| `0.2.9` | **Final `0.2.x` slice**: joins to `join.go`, conditions to `conditions.go`, DDL split (`index.go`/`alter.go`), call-order/interchange tests; examples expansion batches 1-2 (42 examples, every one printing all five dialects, auto-published to `examples.html`) | released (`v0.2.9`) |
| `0.2.10` | **Remaining example layers + hardening**: 59 per-dialect examples incl. `exec` fake driver; security/dialect-extension docs; `Raw` fuzz; race/concurrency tests; MySQL/PostgreSQL literal + multibyte hardening; custom-dialect builder (`NewDialect`) | released (`v0.2.10`) |
| `0.2.11` | **Final `0.2.x` maintenance**: require Go 1.27 (`go.mod`; CI/Pages follow `go-version-file`); no API changes - v0.2.10 remains the feature release | released (`v0.2.11`) |
| `0.2.x` hardening | Benchmarks remain **local/internal only** (no comparison dependencies committed); `Clone`/`StmtCache` race tests (done); `Raw`/`RawSQL` fuzz (done); MySQL legacy-multibyte review (done); custom dialect helper (done) | done / internal |
| `0.3.0` | Codegen (`cmd/squill-gen`) slice 1: `squill-schema/1` JSON -> `schema.go`, dialect type maps in `catalog/codegen`, alias fallback, filters, determinism/gofmt contracts (see [`codegen.md`](codegen.md)) | released (`v0.3.0`) |
| `0.3.1` | Codegen (`cmd/squill-gen`) slice 2: PostgreSQL `-ddl` (positioned lexer/parser, allowlist, fail-closed diagnostics, `ALTER ... ADD COLUMN`, multi-file merge) | released (`v0.3.1`) |
| `0.3.2` | Codegen (`cmd/squill-gen`) slice 3: `rows.go` row structs with `db` tags for `exec.StructScan`, `-row-suffix`, nullable pointer/`sql.Null[T]` fields | released (`v0.3.2`) |
| `0.3.3` | Codegen (`cmd/squill-gen`) slice 4: `harvest` (PostgreSQL) emits read-only `squill-harvest/1` SQL, `-json` auto-detects TSV, `Codegen live` workflow | released (`v0.3.3`; verified against PostgreSQL 16.16) |
| `0.3.4` | Codegen (`cmd/squill-gen`) slice 5: public `squill/gen` (`Config` frozen), `-dsn` live introspection via `database/sql` (`env:`/`file:` DSNs, read-only session, driver hint), `internal/fakedriver` L0 tests, `scripts/livecheck.ps1` | released (`v0.3.4`; pgx == lib/pq parity verified against PostgreSQL 16.16) |
| `0.3.5` | Codegen (`cmd/squill-gen`) slice 6: `harvest` for MySQL, SQLite and Oracle 12c/11g (dialect-aware `-schema`, documented client pipelines) | released (`v0.3.5`; sqlite3 + MySQL 8.4 live-verified, Oracle unit-tested) |
| `0.3.6` | Codegen slice 7: `-ddl` for MySQL/SQLite/Oracle (quoting, identity, table options, qualification rules), Oracle harvest live check | released (`v0.3.6`; Oracle 26ai + 11g XE live-verified) |
| `0.3.7` | Codegen slice 8: fuzz targets for all parsers, DSN redaction, `Codegen live` workflow for PostgreSQL/MySQL/SQLite, generated Pages codegen section | released (`v0.3.7`; DDL fuzz ~79k inputs clean) |
| `0.3.8` | Post-audit codegen hardening: harvest header/literal injection fixes, Go type-expression validation, Oracle read-only transaction, atomic writes, DSN/caps/tag fixes, O(n²) removals, wide-catalog benchmarks | released (`v0.3.8`; see [`audit-0.3.7.md`](audit-0.3.7.md)) |
| `0.3.9` | **Post-audit `exec` hardening** (non-breaking): `StructScan`/`StructAll` cache the column→field plan per result-set shape and reuse one destination slice (219 -> 22 allocations per 100 rows); `StmtCache` prepares outside the lock, adds `NewStmtCacheLimit`/`Len`, and stops caching failed prepares | released (`v0.3.9`) |
| `0.3.10` | **Remaining audit slice + real-port fixes**: render hot-path and `internal/catalog`/`internal/site` allocations; `Or(…)` grouping fix; `squill.Index(expr, n)`; coverage floors + `cmd/catalog` 97.6%; CI runs once per push with `-race` and a nightly fuzz wheel | released (`v0.3.10`) |
| `0.3.11` | **Port follow-through**: unqualified columns (`C`/`NewUnqualifiedField`), interval arithmetic with an explicit anchor (`SubInterval`, `pg.Ago`, pg clock anchors), `pg.AnyOf` for `= ANY($1)`, `pg.WasInserted`, `oracle.ToDate`, `sqlite.Ago`, `squill.Err`, `*Expr` comparators; statement corpus moved out of the repo, catalog 230/230 | released (`v0.3.11`) |
| `0.4.0` | **Parameter budgets, chunking + conformance** (additive: no signature changes): `paramBudget` caps + `InsertBuilder.Chunked`/`InChunked`, driver-free real-engine conformance (generated scripts, engine CLIs in CI). See the handoff below | released (`v0.4.0`) |
| `0.4.1` | **Patch slice**: `DB.Supports(f)`, panic-free `ToSQL` on a zero-value builder (the README code fence had already been fixed in `0.2.x`) | released (`v0.4.1`) |
| `0.4.2` | **Port-feedback API additions + scoped fields + `Cast`/`Op` hardening** (additive): `Ordinal`, `Null[T]`, optional-filter helpers + bind reuse, `StatementKindOf`, derived-table handles and projection-aware fields for nested queries, `Cast` value/SQL binding fix, nested `Op`/predicate operand grouping. See [`handoff-port-feedback.md`](handoff-port-feedback.md) §2.1-2.5, §2.10-2.11 and [`handoff-scoped-fields.md`](handoff-scoped-fields.md) | released (`v0.4.2`) |
| `0.4.3` | **Function matrix + typed DML assignments + checked column metadata + typed output aliases** (additive; deferred from the port batch): per-dialect cells for core semantic helpers, dialect-owned helper enforcement, typed `Assign`/`AssignExpr` + field-based `OnConflict`/`DoUpdate`/`Excluded`, optional SQL-type metadata/value-range checks for bound literals, typed output aliases (`Output[T]`, 2.6). See [`handoff-port-feedback.md`](handoff-port-feedback.md) §2.6-2.9 and [`dialect-ownership.md`](dialect-ownership.md) | released (`v0.4.3`) |
| `0.4.4` | **Literal/raw SQL rendering (`ToRawSQL`)** (additive, security-gated): dialect-bound inline render mode for text-only transports, logging/replay; fail-closed literal writer, no general interpolator over strings. See [`handoff-literal-sql.md`](handoff-literal-sql.md) | released (`v0.4.4`) |
| `0.4.5` | **Derived dialects + user-supplied function cells + factory-mixing errors** (additive, last `0.4.x` core slice): `DeriveDialect(base).Functions(...)` lets a service register missing function data (for example `greatest`) on its own dialect instance without changing built-ins; `SemanticFunc[T]` calls matrix ids; nested statements from a different factory fail closed; `Owned` keeps base family plus derived instance identity. See [`handoff-dialect-extension.md`](handoff-dialect-extension.md) | released (`v0.4.5`) |
| `0.5.0` | Cross-dialect render and portability analysis: `RenderTo`/`RenderLiteralTo`, `CheckPortability` + `PortabilityReport`, error classification | released (`v0.5.0`) |
| `0.5.1` | Migration tools: `squill-migrate` CLI, DDL/JSON/TSV parsing, type mapping, manifest/report, validation | released (`v0.5.1`) |
| `0.5.2` | Schema migrations completion: schema diffing (`-from`/`-to`), migration safety checks, management hooks (`GetMigrationHistory`/`MarkMigrationApplied`), report enhancements, Oracle schema story; plus shared parser/codegen/core foundation (ALTER breadth, CHECK/index capture, enriched `gen` emission, import node-gap closure) for the `0.6.0` SQL-first import | candidate; see [`handoff-schema-migrations.md`](handoff-schema-migrations.md) |
| remaining `0.5.x` | Schema and row copy using generated rows | later |
| `0.6.0` | **SQL-first import/advisor (pillar 1 — parser foundation)**: extend `squill/schema` DDL lexer into a statement-level parser for the safe subset (SELECT/INSERT/UPDATE/DELETE/VALUES/CTE/UNION); positioned diagnostics, fail-closed. See [`handoff-sql-import.md`](handoff-sql-import.md) | released 2027-01-01 |
| `0.6.1` | **SQL-first import/advisor (pillar 2 — AST → builder emitter)**: parse AST → Go builder code (inverse of `ToSQL`); deterministic gofmt-clean output reusing `gen/`; round-trip property against `testdata/sql/corpus`; folds in the `0.5.x` row-copy slice | released 2027-01-02 |
| `0.6.2` | **SQL-first import/advisor (pillar 3 — portability/advisor)**: capability-manifest-driven portability reports with `Reason`/`Alternate` from matrix cells; no auto-substitution | released 2027-01-02 |
| `0.6.3` | **SQL-first import/advisor (pillar 4 — `squill-lint`)**: separate module/CLI, test-mode + vet-mode, full rule set from [`handoff-lint.md`](handoff-lint.md) | released 2027-01-02 |
| `0.7.0` | **Dialect expansion**: custom-dialect authoring completion (implemented on main: `PaginationTies`, `ParamBudgets`, `Name`, regex style, null-safe equality, `DROP INDEX ... ON table`, backslash-unsafe literals; see [`handoff-dialect-authoring.md`](handoff-dialect-authoring.md)), then SQL Server / MariaDB / DuckDB as promoted or community recipes | planned; authoring prerequisite implemented on main |
| `0.8.x` | **Agent-facing authoring / guardrails** (idea, unscheduled): helper-first function catalog for editors/agents, builder-mutation playbook, optional agentic/MCP query builder (static-analyzer rules planned with the `0.6.0` advisor, [`handoff-lint.md`](handoff-lint.md)). See the note below | idea (not scheduled) |

Release numbers are **ship-order labels**: the rows above map each number to its
scope, and candidate handoff files are content-named (`handoff-<scope>.md`) so a
scope can move between numbers without renaming files. The planned release lives
in each handoff's status line; a shipped scope takes the tag's number.

### Handoff to `0.3.0` (codegen)

The operative specification is [`codegen.md`](codegen.md): slices
`0.3.0`-`0.3.6`, schema JSON v1, the DDL subset, type mapping, the
generated-output contract and the L0-L3 test layers. Summary of the binding
constraints:

- **Toolchain**: Go 1.27 (module directive); core and `exec` stay zero third-party
  dependencies — keep the generator in `cmd/squill-gen`, and put any driver-based
  live introspection in a **separate nested module** only after explicit approval.
- **Inputs**: offline `-ddl`/`-json` (stdlib subset parser) first; live `-dsn`
  introspection second. Use `catalog/types/*.json` + `catalog/functions/*.json`
  for mapping and `catalog/codegen/<dialect>.json` for SQL -> Go types; unknown
  DB types fall back to a generated `[]byte` alias (or `[]byte`), never silence.
  `squill.NativeType` is for casts, not `Field[T]` type arguments.
- **Outputs**: deterministic, gofmt-clean Go (schema vars + `NewField[T]`, optional
  row structs with `db` tags); generated identifiers are the trust boundary
  (`Table`/`Field` only, never interpolated SQL).
- **Approval gates**: any DB driver dependency; each release tag. `0.3.0` is not
  tagged until the codegen definition of done is green and reviewed.
- **Later**: `0.4.0` parameter budgets + conformance (additive; handoff below),
  then
  `0.5.x` migration/portability (own-AST analyzer, retargeting design),
  `0.6.0` SQL-first import/advisor (separate module), `0.7.0` dialect expansion.

### Handoff to `0.4.0` (parameter budgets + conformance, additive)

The operative kickoff document - scope, workstreams, deferred audit backlog,
verification recipes and release mechanics - is
[`handoff-0.4.0.md`](handoff-0.4.0.md). The summary below is the design
rationale.

`0.4.0` is **additive**: no public signature changes. The `...Expr` tightening
of the condition methods (item 2 below) was the planned break and is now
**not scheduled** - the guide
[`migrating-from-go-sqlbuilder.md`](migrating-from-go-sqlbuilder.md) recommends
writing conditions as `Expr` anyway, so a future tightening would be a no-op for
call sites that follow it.

Non-goals: renaming `DB` (churn for cosmetics; add
`func (db *DB) Supports(f Feature) bool` instead, which is patch-sized and
belongs in `0.3.x`), and `DB.Interpolate` (deferred — see takeaway 6 above).

1. **Parameter budget** (`MaxParams`/`MaxInList`). Servers reject over-budget
   statements after a *successful* build, which is the worst moment to find
   out. Expose the limits as an **optional** dialect interface
   (`paramBudget{ maxParams() int; maxInList() int }`, 0 = no cap) — the same
   pattern as `tiesPaginator` — so external `NewDialect` implementations keep
   compiling. Reference values: PostgreSQL 65,535 binds, MySQL 65,535, SQLite
   32,766 (999 before 3.32), Oracle 65,535 binds but **1,000 expressions per
   `IN` list** (a separate knob). Chunking must live in the builder
   (`InsertBuilder.Chunked`), because `exec` only sees `Statement`/`ToSQL` and
   cannot re-render a subset of rows; `exec.ExecBatch` stays sequential and
   documents that it does not split. An over-budget `In(...)` fails closed with
   an error naming the limit and `InChunked`, never a silent `OR` rewrite.

2. **Typed conditions — not scheduled**: `Where`/`Having`/`Update.Where`/
   `Delete.Where`/`Insert.Where` taking `...Expr` would make a request-derived
   string a compile error instead of raw SQL (`expr.go` `toExpr`), and it would
   have to extend to `And`/`Or`/`Not`, which accept raw strings today. Deferred
   rather than dropped: `Select`/`From`/`GroupBy`/`OrderBy` would keep `...any`,
   and the two breaks to document are `Where(conds...)` over a `[]any` (use
   `[]squill.Expr`) and `Where("deleted_at IS NULL")` (use `squill.Raw`).
   [`migrating-from-go-sqlbuilder.md`](migrating-from-go-sqlbuilder.md) §2
   already recommends passing only `Expr` values, which makes the change a no-op
   for call sites that follow it - that habit is the reason deferring is cheap.

3. **Real-engine conformance**: a nested module with drivers, tiered CI, was
   the plan; **superseded** by the driver-free harness (`internal/conformance` +
   `cmd/conformance` + `conformance.yml`), which runs the generated scripts with
   each engine's own client. No dependency is added, so the approval gate that
   this item used to carry no longer applies. Oracle `slim` + MariaDB nightly
   tiers are dropped with it: Oracle stays covered by the codegen live workflow
   and the release-note verification, MariaDB has no separate dialect.

Patch-sized items that did not need a minor, shipped in `0.4.1`: `DB.Supports`
and the zero-value `ToSQL` guard. The README code fence that was listed with
them had already been fixed in `0.2.x`, so it is not part of the slice.

### Candidate for `0.4.2` (port-feedback API additions, additive)

Status: **shipped in `v0.4.2`** - with the scoped-fields scope below and the
2.10/2.11 hardening. Items 2.6 (typed output aliases) and 2.7-2.9 are
**deferred to `0.4.3`**. The spec is
[`handoff-port-feedback.md`](handoff-port-feedback.md) §2.1-2.5, §2.10-2.11.
Scope is **frozen for `0.4.2`**: new port-feedback reports are triaged into
`0.4.3` or later, never added here.

The port finished with 8 `Raw` sites - 7 positional (`GROUP BY 1` / `ORDER BY 1
DESC`) and 1 `NULL` literal - and parameter counts up from 3-5 to 11-25 because
each literal is bound and each reused expression re-binds its constants. The
transport also has to classify reads by `HasPrefix("SELECT")`.

Candidate scope for the release (all additive; `Statement` itself is not
changed). The handoff numbers these 2.1-2.11 and keeps optional-filter helpers
(2.3) and bind reuse (2.4) as separate slices; they are one bullet here. Items
6-8 (below) are deferred to `0.4.3`; items 9-10 are the accepted hardening in
`0.4.2`.

1. `squill.Ordinal(n)` positional select reference - `GroupBy(Ordinal(1))`,
   `OrderBy(Desc(Ordinal(1)))` - with a dialect cell for `GROUP BY` ordinals.
   A builder-aware `GroupBySelect`/`OrderBySelect` that re-emits the nth
   projection is the portable follow-up, but duplicates binds until item 3.
2. `squill.Null[T]()` typed literal `NULL` (plus `Case[T].ElseNull()`), so
   `CASE ... ELSE NULL` and nullable projections do not need `Raw("NULL")`.
   Distinct from `Else(nil)`/`Val(nil)`, which bind a nil parameter.
3. Optional-filter helpers (`OptionalEq`, `OptionalILikePrefix`) and an opt-in
   bind-reuse mode / shared `Param(v)` for numbered-bind dialects, so the
   `($n = '' OR col = $n)` idiom and repeated constants stop multiplying
   parameters. `?` dialects stay byte-identical (two binds).
4. `StatementKindOf(stmt)` / read-only metadata through an optional interface
   (not a `Statement` change), so a transport does not have to guess read vs
   write from the SQL prefix: a squill `WITH ... SELECT` is a read but
   `HasPrefix("SELECT")` calls it a write.
5. Typed output aliases (`Output[T]`) for outer `Where`/`OrderBy` references -
   design spike only in `0.4.2`; **landed in `0.4.3` as
   `AsOutput[T](expr, alias)`**. An alias reference remains an identifier
   reference and never becomes a `GROUP BY` resolution rule: PostgreSQL
   resolves a bare name to an input column first, so `GROUP BY "service"` would
   group raw values instead of the `COALESCE(NULLIF(service, ''), '(unknown)')`
   expression (documented on `AsOutput`). The nested/subquery scoping problem it
   touches continues as the `0.4.3` candidate below.
6. Function matrix + typed helpers: core semantic helpers (`squill.Least`,
   `squill.DateTrunc`, plus existing `Coalesce` and friends) rendered through a
   per-dialect cell matrix next to `features.go` (`Native` / deterministic
   `Emulated` / `None` fails closed), and dialect-only helpers (`pg.ToChar`,
   `pg.JSONBArrayElementsText`, `pg.Concat`, ...) for functions with no
   portable semantics, tagged so another factory rejects them. The matrix is a
   gap register, not a name translator: PG `LEAST` ignores NULLs while SQLite
   scalar `min(a,b)` and MySQL `LEAST` return NULL, and `concat`/`to_char`
   differ per dialect too - so differing semantics go in the gap register with
   a valid alternate, never a silent alias. `Func` stays the validated
   long-tail escape hatch (outside the matrix); the same matrix feeds `0.5.x`
   portability/retarget reports. `squill.Coalesce` already replaces the hub's
   `Func("coalesce", ...)` line today.
7. Typed DML assignments: field-based `Assignment` constructors
   (`f.Assign(v)` / `f.AssignExpr(expr)`) feeding a new `Update.Assign(...)`,
   insert rows and the existing upsert `DoUpdateSet`, plus field-based
   `OnConflict`/`DoUpdate`/`Excluded` helpers. Today `Update.Set` and
   `Assign` take `col string, val any`, so the hub's `user.go` updates call
   `.Name()` and lose value type-checking and table ownership (five UPDATEs),
   and `user_credential.go`'s upsert makes 22 `.Name()` calls across `Columns`,
   `OnConflict` and `DoUpdateSet` (`Excluded[any]`), with `Columns`/`Values`
   positionally coupled; `activity_log.go`'s insert adds 10 more `.Name()`
   calls in a positional 10-column `Columns`/`Values` pair. Typed row/upsert
   assignments and field-based `OnConflict`/`Excluded` cover them.
8. Checked column metadata / value ranges: optional SQL type metadata on
   fields (explicit or emitted by `squill-gen` from the dialect type maps) so
   bound literals that overflow the real column (e.g. an `int64` value for an
   `integer`/`int4` column) fail closed at `ToSQL` with column/type/value
   instead of at the server or via silent truncation on non-strict engines;
   applies on field predicates and item 7's typed assignments, expressions stay
   server-checked.
9. **In scope for `0.4.2` - `Cast` value/SQL ambiguity (§2.10):** a plain Go
   string currently renders as raw SQL (`Cast[time.Time](bucket, "timestamp")`
   interpolates unquoted); fail closed on the ambiguous plain-string input or
   split `CastVal`/`CastExpr` so a value always binds and raw SQL stays
   explicit (`Raw`/`Expr`). Security hardening; reproduced in the recap port.
10. **In scope for `0.4.2` - nested `Op`/predicate operands (§2.11):**
    `Op(iteration.Eq(1), "=", true)` renders a chained comparison
    (`("iteration" = $6 = $7)`, invalid). Parenthesise compound operands by
    precedence (or reject impossible boolean operands at render) and consider a
    typed boolean-flag helper; tests for nested comparisons and arithmetic
    precedence.

Non-goals: changing `Raw` semantics; accepting bare `int` in
`GroupBy`/`OrderBy`; an alias-based `GROUP BY` helper that ignores PostgreSQL
precedence; breaking the `Statement` interface; any hub/db-rest-specific code
in core.

### Scoped fields (shipped in `0.4.2`)

Status: **shipped in `v0.4.2`**, together with the port-feedback batch above.
The operative spec is [`handoff-scoped-fields.md`](handoff-scoped-fields.md).

The same hub port left ~14 `NewUnqualifiedField` references to the deduped
subquery (`FROM (...) AS "d"`). That works only while the outer query has a
single FROM source: any join, second derived table, correlated outer reference
or extra nesting makes the names ambiguous, and the server rejects it at
execution rather than the builder at render (`TestUnqualifiedFieldIsAmbiguousInJoins`
pins today's lenient rendering). `Subquery(q, "d")` returns only `Expr`, so
there is no alias-qualified field handle like `Table.As(alias)` or
`CTE.Ref()`.

Candidate scope (additive; `NewUnqualifiedField` rendering and `Subquery` stay
as they are):

1. Derived-table alias handle, e.g. `d := squill.SubqueryAs(q, "d")` (name TBD),
   usable in `From(d)` and `d.Field[T]("col")` -> `"d"."col"` (quoted per
   dialect; Oracle alias without `AS` as today). Removes the ambiguity without
   string-built SQL.
2. Projection-aware typed fields: look up a column against the subquery's own
   select list (`As` aliases and bare `Field`s) and fail closed on unknown
   names; `T` stays the caller's declaration, because a `Field[T]` erases `T` at
   the `Expr` boundary and there is no expression type inference to cross-check
   it. CTE `Ref()` gains the same field helper, honouring `.Columns(...)` when
   declared.
3. Build-time ambiguity check (design decision): the builder knows how many
   relations are in scope. Decide between a strict mode that rejects an
   unqualified `NewUnqualifiedField` when a statement has joins / multiple
   sources / nested scopes, and keeping the lenient default while documenting
   scoped handles as the nested-query rule. Existing single-table
   UPDATE/`RETURNING` usages must keep rendering unqualified.
4. Document the nested-scope rule: one relation in scope may use unqualified
   names; subquery outputs and correlated references use the alias/table handle;
   `RETURNING` stays unqualified by design.

Non-goals: auto-qualifying existing `NewUnqualifiedField` (changes SQL text and
cannot pick the right scope for correlated references); changing `Subquery`'s
signature; parsing SQL or introspecting schemas.

### Candidate for `0.4.3` (typed output aliases + function matrix + typed DML assignments + checked column metadata, additive)

Status: **shipped in `v0.4.3`** - all `0.4.3` slices are implemented and
released: dialect helper ownership, checked column metadata (§2.9), typed DML
assignments (§2.8), typed output aliases (`AsOutput[T]`/`Output[T]`, §2.6) and
the function matrix (§2.7: `FunctionSupport`/`FunctionMatrix`,
`NewDialect.Functions`, `Least`/`DateTrunc` cells, dialect-only helper rows).
See [`handoff-port-feedback.md`](handoff-port-feedback.md) and
[`dialect-ownership.md`](dialect-ownership.md).

### Candidate for `0.4.4` (literal/raw SQL rendering `ToRawSQL`, security-gated)

Status: **released in `v0.4.4`** - security-gated (roadmap takeaway 6: explicit
approval required before tag/release). The operative spec is
[`handoff-literal-sql.md`](handoff-literal-sql.md).

`ToSQL()` returns `(sql, args)`; text-only transports and tooling need a
complete SQL string. `ToRawSQL() (string, error)` would render bound values as
dialect literals through an inline `ctx` mode (the dialect that rendered the
statement quotes its args), not by post-processing `ToSQL` output. Motivation:
the worker's `utils.Query` text path still uses go-sqlbuilder's interpolator,
which rejects non-byte slices (`pg.AnyOf`'s `[]string` →
`ErrInterpolateUnsupportedArgs`); logging, replay and conformance want literal
SQL. No `Statement` interface change (optional interface + helper). The
literal writer is fail-closed per value kind (NUL everywhere, PostgreSQL
backslash, MySQL non-ASCII by default; nil/bool/int/float/string first, then
bytes/time/slices only with real-engine conformance). `ToRawSQL` does not
replace `ToSQL` for execution.

### Candidate for `0.4.5` (derived dialects + user-supplied function cells + factory-mixing errors, additive)

Status: **released in `v0.4.5`** - last `0.4.x` core slice. The operative
spec is [`handoff-dialect-extension.md`](handoff-dialect-extension.md).
Additive; no `Statement`/`Dialect` interface changes and no global registry.

The function matrix is compile-time closed, so a dialect/function combination
squill has not modelled yet (for example PostgreSQL `GREATEST`) forces waiting
for a core release or falling back to unvalidated `Func[T]("NAME", ...)`.
Scope: `DeriveDialect(base)` clones base behavior into a separate instance and
lets the caller add user-supplied `Functions` cells (new function ids with
validated SQL names, or `SupportNone` gaps; no emulation/raw SQL);
`SemanticFunc[T]` invokes a matrix id from a user-side typed helper; user data
stays per-instance while built-in rows and `FunctionMatrix()` stay unchanged.
Derived dialects keep the base built-in family for existing `Owned` helpers and
get their own instance identity for user helpers. Nested statements from a
different dialect identity (`pg.Default` inside `myPG`, `myPG1` inside `myPG2`)
fail closed at `ToSQL()` instead of rendering through the outer factory.

### Later candidate (with the `0.6.0` advisor) - static analysis / `squill-lint`, optional separate module

Status: **candidate** - moved out of the `0.4.x` line; planned with the `0.6.0`
SQL-first import/advisor, optional separate module/CLI. Core stays
zero-dependency and render behavior is unchanged. The operative spec is
[`handoff-lint.md`](handoff-lint.md).

A `go/analysis`/vet-style linter plus a zero-dep `go/parser` baseline for
service `tools/lint` tests. Scope: unqualified-field scope (joins/nested
subqueries), duplicate output names, redundant `Func`/string-column/
`Set(f.Name())` escape-hatch usage, `Cast`/`Op` footguns, `HasPrefix("SELECT")`
classification where `StatementKindOf` exists, schema/`db`-tag drift, and
bypasses of the `0.4.3` runtime guardrails (raw spellings of `Owned` dialect
helpers or function-matrix semantic helpers, a new dialect helper missing
`own(...)`, and semantic helpers on statically known `SupportNone` cells -
cross-factory use of an owned helper is already fail-closed at runtime with
`*DialectMismatchError`). It is enforced either by a `tools/lint` test package
already covered by `go test ./...` or by `go vet -vettool=...` in CI; `go build`
cannot run analyzers. Non-goals: compile-time struct introspection/reflection in
core (codegen is the single-source answer), DB introspection, and auto-rewriting
non-mechanical code.

### Later idea - agent-facing authoring / guardrails (unscheduled)

Motivation from the same hub port: an agent translated
`COALESCE(SUM(COALESCE(retry,0)), 0)` into
`squill.Func[int64]("coalesce", squill.Sum(squill.Coalesce(bauOutRetry, 0)), int64(0))`
on the line right after it had already used `squill.Coalesce(...)`. The typed
helper exists (`squill.Coalesce(squill.Sum(...).Value, int64(0))`) but the
escape hatch was easier to reach than discovering the helper and the `.Value`
rule. The 0.4.2 function matrix is the first step (one helper per semantic
function + per-dialect cells); this idea captures the authoring/guardrail layer
after 0.5-0.7:

- Static-analyzer rules are planned with the `0.6.0` advisor
  ([`handoff-lint.md`](handoff-lint.md)); this idea keeps the helper catalog,
  builder-mutation guidance and optional agentic/MCP builder.
- Machine-readable helper/function catalog generated from the 0.4.2 matrix +
  `catalog/functions/*.json`; a short helper-first playbook/skill for service
  repos so agents pick `Coalesce` / `Least` / ... instead of `Func[...]("name")`.
- Builder-mutation guardrail: builders are mutable fluent receivers, so a
  shared/template base reused as `base.Where(x)` / `base.Where(y)` accumulates
  both predicates (and races across requests). Playbook/analyzer rule: build
  fresh inside the request, or `base.Clone()` per derivation when a template is
  genuinely shared; flag package-level/constructor builders mutated in more
  than one place. The hub's `ListUsersWithRoles` is correct as written (fresh
  local builder, no Clone needed). Copy-on-write `With...` methods can be
  evaluated later if the mutation trap keeps biting.
- Optional agentic/MCP builder or CLI that composes squill statements through
  the semantic helpers and reports unsupported cells, instead of emitting raw
  strings.

Non-goals: natural-language SQL generation in core, any runtime agent
dependency, and removing `Func`/`Raw` as documented escape hatches.

Rules: catalog has no silently-missing construct (230/230 implemented); every dialect-specific
behavior is a `features.go` cell with
behavior tests; README matrix is regenerated; security/trust-boundary docs are
updated with any new raw/literal sink; no tags or releases without approval.
