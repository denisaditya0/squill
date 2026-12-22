# Roadmap and cross-language SQL-builder survey

This document records the survey of SQL query builders across languages that
informed the `0.2.x` core-completion slices, and the ordered handoff plan:
`0.3.x` codegen, `0.4.0` pre-1.0 API hardening, `0.5.x` migration
tools. Each release candidate is prepared on `main` and handed off for explicit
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
| `0.4.0` | **Parameter budgets, chunking + conformance** (additive: no signature changes): `Dialect.MaxParams()`/`MaxInList()` + `InsertBuilder.Chunked`/`InChunked`, real-engine conformance tests. See the handoff below | planned |
| `0.5.x` | Migration tools: cross-dialect portability/retargeting checks, schema and row copy using generated rows | later |
| `0.6.0` | **SQL-first import/advisor**: optional separate module that parses raw SQL/DDL (GoSQLX or approved parser) into squill AST for a documented safe subset, plus advisor/portability reports driven by the capability manifest; unsupported constructs fail closed, never a silent transpile | planned |
| `0.7.0` | **Dialect expansion**: SQL Server / MariaDB / DuckDB via the custom-dialect builder | planned |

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

3. **Real-engine conformance**: the matrix is currently asserted only as
   strings against a fake `database/sql/driver`, so an emulation can be
   syntactically perfect and semantically wrong (`ILIKE` -> `LOWER() LIKE
   LOWER()` under non-ASCII collations; `NULLS LAST` as a leading boolean sort
   key; MySQL `LIMIT 18446744073709551615 OFFSET n`; Oracle `MERGE` upsert not
   being statement-atomic like `ON CONFLICT`). Put the suite in a **nested
   module with its own `go.mod`** so `go test ./...` stays dependency-free and
   drivers never reach core/`exec` (explicit approval required, per the rules
   below). Tier it: PostgreSQL 16 + MySQL 8 + SQLite on every PR; Oracle
   `slim` 19c + MariaDB nightly, since `slim` alone will dominate the 15-minute
   timeout. Also raise the existing tests to `-race` (they already exist but
   run without it) and add a nightly `go test -fuzz=FuzzRawPlaceholders
   -fuzztime=10m`.

Patch-sized items that do not need a minor: the broken README code fence around
the prepared-statement sample, the zero-value `ToSQL` nil-deref guard, and
`DB.Supports`.

Rules: catalog has no silently-missing construct (230/230 implemented); every dialect-specific
behavior is a `features.go` cell with
behavior tests; README matrix is regenerated; security/trust-boundary docs are
updated with any new raw/literal sink; no tags or releases without approval.
