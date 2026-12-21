# squill reference — public surface map

This is the map of everything squill exposes, grouped the way you write SQL:
**statements** (the outside: `SELECT`, `INSERT`, `UPDATE`, `DELETE`, ...) →
**clauses** (`WHERE`, `GROUP BY`, `HAVING`, `ORDER BY`, ...) → **expressions /
predicates** → **functions / aggregates** (core available; windows/modifiers
planned).

Legend: ✅ available today · 🧭 planned / designed, not implemented.

> Keep this file in sync whenever public API changes. `AGENTS.md` requires it.
> **Live progress** is tracked construct-by-construct in `catalog/constructs.json`
> and published to <https://denisaditya0.github.io/squill/catalog.html>, which is
> regenerated automatically by `cmd/site` in the Pages workflow on every push
> (`go run ./cmd/catalog` validates the data; no HTML is edited or committed).
> Harvested function inventories live in `catalog/functions/` (see
> `catalog/SOURCES.md`). The tables below are the human-readable reference; the
> catalog is the data source for progress counts.

## 1. Entry points

| What | Where | Status |
|---|---|---|
| Dialect-bound factory: `db := squill.New(squill.Postgres)` | `squill` | ✅ |
| Built-in dialects: `Postgres`, `MySQL`, `SQLite`, `Oracle12`, `Oracle11` (`Oracle` = `Oracle12`) | `dialect.go` | ✅ |
| Builtin list: `squill.BuiltinDialects()` | `features.go` | ✅ |
| Per-dialect shortcuts: `pg.Default`, `mysql.Default`, `sqlite.Default`, `oracle.Default`/`V12`, `oracle.V11` + package-level `Select/SelectFrom/InsertInto/Update/DeleteFrom/Union/UnionAll/With/WithRecursive/RawSQL` | `squill/pg`, `/mysql`, `/sqlite`, `/oracle` | ✅ |
| Dialect introspection: `d.Name()`, `d.Quote`, `d.Placeholder`, `d.Support(f)`, `d.Supports(f)`, `d.CompilePagination` | `Dialect` interface | ✅ |
| Capability matrix: `squill.SupportMatrix()`, `SupportMatrixMarkdown()`, `AllFeatures` | `features.go` | ✅ |

## 2. Statements (top-level builders — the "outside")

Every statement renders to `(sql, args)` via `ToSQL()` and satisfies
`squill.Statement` (used by `squill/exec`).

| Statement | Factory | Status | Notes |
|---|---|---|---|
| `SELECT` | `db.Select(cols...)` / `db.SelectFrom(t)` | ✅ | `cols` = typed fields, `Raw`, `As(...)`, `Subquery`, or raw string; empty = `SELECT *` |
| `INSERT` | `db.InsertInto(t)` | ✅ | `.Columns(...)`, `.Values(...)` (repeatable), `.Returning(...)`, `.With(...)` |
| `UPDATE` | `db.Update(t)` | ✅ | `.Set(col, val)`, `.Where(...)`, `.Returning(...)`, `.With(...)` |
| `DELETE` | `db.DeleteFrom(t)` | ✅ | `.Where(...)`, `.Returning(...)`, `.With(...)` |
| `UNION` / `UNION ALL` | `db.Union(first, rest...)` / `db.UnionAll(...)` | ✅ | `.Union/.UnionAll`, `.OrderBy`, `.Limit`, `.Offset`, `.With` |
| Raw SQL command | `db.RawSQL(sql, args...)` / `pg.RawSQL(...)` | ✅ | `?` placeholders rewritten per dialect; `??` literal `?` |
| `WITH` / `WITH RECURSIVE` | `db.With(name, q)` / `db.WithRecursive(name, q)` + `.With(ctes...)` on any statement | ✅ | `.Columns(...)`, `.Ref()` for FROM; Oracle omits `RECURSIVE` |
| `CREATE TABLE` | — | 🧭 planned | see `docs/adding-a-node.md` |
| `CREATE INDEX` / `ALTER TABLE` / `DROP` / `TRUNCATE` | — | 🧭 planned | use `RawSQL` meanwhile |
| `MERGE` / upsert (`ON CONFLICT` / `ON DUPLICATE KEY`) | — | 🧭 planned | |
| Transaction control (`BEGIN`, `COMMIT`, ...) | not AST — `squill/exec` | ✅ | `exec.WithTx`; savepoints via `Tx.Savepoint/RollbackTo` |

## 3. Clauses

### SELECT
| Clause | Method(s) | Status | Notes |
|---|---|---|---|
| Projections | `Select`, `Columns`, `As(expr, alias)` | ✅ | typed fields, `Raw`, strings, subqueries |
| `DISTINCT` | `Distinct()` | ✅ | |
| `FROM` | `From(tables...)` | ✅ | `*Table`, `Subquery(q, alias)`, raw string |
| Joins | `InnerJoin`, `LeftJoin`, `RightJoin`, `FullJoin`, `CrossJoin` | ✅ | `(target, on...)`; `on` = Expr / string / nil, ANDed; unsupported → `*UnsupportedError` |
| `WHERE` | `Where(conds...)` | ✅ | conds ANDed, `nil` skipped; empty → no `WHERE` |
| `GROUP BY` | `GroupBy(exprs...)` | ✅ | |
| `HAVING` | `Having(conds...)` | ✅ | ANDed, `nil` skipped |
| `ORDER BY` | `OrderBy(terms...)` | ✅ | `Asc/Desc(...)`, `.NullsFirst()`, `.NullsLast()` (emulated on MySQL) |
| `LIMIT` / `OFFSET` | `Limit(n)`, `Offset(n)` | ✅ | `uint64`; dialect pagination rules (Oracle 11g ROWNUM wrap) |
| Locking (`FOR UPDATE` / `FOR SHARE`) | — | 🧭 planned | |
| `QUALIFY`, `FETCH FIRST`, `LATERAL` | — | 🧭 planned | |

### INSERT / UPDATE / DELETE
| Clause | Method(s) | Status | Notes |
|---|---|---|---|
| Target | `InsertInto(t)`, `Update(t)`, `DeleteFrom(t)` | ✅ | table/raw |
| Columns | `Insert.Columns(...)` | ✅ | |
| Values | `Insert.Values(...)` | ✅ | non-Expr = bound value; `Raw(...)` for expressions |
| Assignments | `Update.Set(col, val)` | ✅ | non-Expr = bound; `Raw("credits + ?", 1)` for expressions |
| Conditions | `Update.Where`, `Delete.Where` | ✅ | ANDed, `nil` skipped |
| Output | `.Returning(exprs...)` | ✅ / 🧭 | PG + SQLite native; MySQL/Oracle → `*UnsupportedError`; renders columns unqualified (`RETURNING "id"`) |

### UNION
| Clause | Method | Status |
|---|---|---|
| Branches | `Union(q)`, `UnionAll(q)` | ✅ |
| `ORDER BY` / `LIMIT` / `OFFSET` | `OrderBy`, `Limit`, `Offset` | ✅ |
| `WITH` | `With(ctes...)` | ✅ |

## 4. Expressions and predicates

`Field[T]` is an alias for `Value[T]`: every typed expression below shares the
same predicate methods, so `HAVING COUNT(*) > 5` is `CountStar().Gt(int64(5))`.

| Kind | API | Status | Notes |
|---|---|---|---|
| Table | `T(name)` / `NewTable(name)`, `t.As(alias)`, `t.Col(name)`, `t.Name()`, `t.Alias()` | ✅ | aliases use `AS` except Oracle |
| Typed value | `Value[T]`, `NewField[T](table, "col")`, `NewValue[T](expr)` | ✅ | `Field[T]` = `Value[T]`; predicates check `T` |
| Comparison predicates | `Eq`, `Ne`, `Gt`, `Gte`, `Lt`, `Lte` | ✅ | bind `T` value |
| Comparisons | `EqField`, `NeField`, `EqExpr` | ✅ | joins / correlated subqueries / any typed value |
| Range | `Between(lo, hi)`, `NotBetween(lo, hi)` | ✅ | both bounds bound |
| Nullability | `IsNull`, `IsNotNull` | ✅ | |
| Pattern | `Like`, `NotLike`, `ILike`, `NotILike` | ✅ | `ILIKE` native on PG, `LOWER() ... LIKE LOWER()` elsewhere |
| Sets | `In(vals...)`, `NotIn(vals...)`, `InQuery(q)`, `NotInQuery(q)` | ✅ | empty `In` → `1 = 0`; empty `NotIn` → `1 = 1` |
| Subqueries | `Exists(q)`, `NotExists(q)`, `Subquery(q, alias)` | ✅ | |
| Boolean combinators | `And(...)`, `Or(...)`, `Not(...)` | ✅ | `nil` skipped; `And/Or` with no args → `nil`; nested `Or` auto-parenthesised |
| Ordering terms | `Asc(e)`, `Desc(e)`, `.NullsFirst()`, `.NullsLast()` | ✅ | |
| Aliasing | `As(x, alias)` | ✅ | |
| Bound value | `Val[T](v)` | ✅ | bound parameter, usable anywhere an `Expr`/`Value[T]` is accepted |
| Raw expression | `Raw(sql, args...)`, `RawValue[T](sql, args...)` | ✅ | `?` placeholders, `??` escape, arg mismatch = error |
| Arithmetic | `Add`, `Sub`, `Mul`, `Div`, `Mod` (generic over `Number`) | ✅ | renders parenthesised `(a + b)`; pass `Val(...)` for constants |
| `CASE` | `NewCase[T](operand any)` → `.When(cond, result)`, `.Else(v)` | ✅ | nil operand = searched CASE; embeds `Value[T]` (pass `.Value` to helpers like `Sum`) |
| `CAST` | `Cast[T](expr, "numeric(10,2)")` | ✅ | type text validated against a strict type-name pattern |
| `IS DISTINCT FROM`, `IS TRUE/FALSE`, `ANY/ALL`, row values | — | 🧭 planned | need new Feature cells for emulation |

## 5. Functions, aggregates and window functions

| Kind | API | Status | Notes |
|---|---|---|---|
| Generic function | `Func[T](name, args...)` | ✅ | name validated (identifier / dotted path); non-Expr args bound; strings are values |
| Keyword / niladic value | `Keyword[T](name)` | ✅ | bare SQL keyword without parentheses, e.g. `CURRENT_TIMESTAMP`, `SYSTIMESTAMP` |
| Cast | `Cast[T](x, type)` | ✅ | see §4 |
| Scalar wrappers | `Lower`, `Upper`, `Length`, `Substr`, `Coalesce`, `NullIf`, `Round`, `Abs` | ✅ | portable names mapped through `Func`; non-Expr args bound |
| Per-dialect "now" | `pg.Now()`, `mysql.Now()`, `sqlite.Now()`, `oracle.Now()` | ✅ | `now()`, `NOW()`, `CURRENT_TIMESTAMP`, `SYSTIMESTAMP` |
| Aggregates | `Count`, `CountStar`, `CountDistinct`, `Sum[T]`, `Avg[T]`, `Min[T]`, `Max[T]` | ✅ | return `*Agg[T]` (embeds `Value[T]`): predicates + chained modifiers work on the result |
| Aggregate modifiers | `Agg.Distinct()`, `Agg.OrderBy(...)`, `Agg.Filter(cond)`, `Agg.WithinGroup(...)` | ✅ | `Filter`: native PG/SQLite, `CASE WHEN` emulation MySQL/Oracle. `OrderBy`: native PG/SQLite (3.44+), else `*UnsupportedError`. `WithinGroup`: native PG/Oracle, else `*UnsupportedError` |
| Ordered-set aggregates | `PercentileCont(frac, expr)`, `PercentileDisc(frac, expr)` | ✅ | `PERCENTILE_*(?) WITHIN GROUP (ORDER BY expr)`; fraction bound; PG/Oracle native |
| Portable string aggregate | `StringAgg` | 🧭 planned | dialect-specific: `string_agg` / `group_concat` / `listagg` |
| Window functions | `RowNumber`, `Rank`, `DenseRank`, `Ntile`, `Lead`, `Lag`, `FirstValue`, `LastValue`, `WindowFunc[T](name, args...)` → `.Over(...)` | ✅ | `Lead(v [, offset])`; use `WindowFunc("LEAD", v, offset, default)` for a default-value arg; `Over(...)` is required |
| Window spec | `Over(PartitionBy(...), OrderBy(...), RowsBetween/RangeBetween/GroupsBetween(...))` | ✅ | bounds: `UnboundedPreceding()`, `Preceding(n)`, `CurrentRow()`, `Following(n)`, `UnboundedFollowing()` |
| Aggregate as window | `Sum(x).Over(...)`, `CountStar().Filter(cond).Over(...)` | ✅ | syntax order: `agg(...) [WITHIN GROUP (...)] [FILTER (WHERE ...)] [OVER (...)]` |
| GROUPS window frame | `GroupsBetween(...)` | ✅ PG/SQLite only | MySQL/Oracle/Oracle 11g return `*UnsupportedError` (`FeatureWindowFrameGroups`) |

Files: `value.go` (`Value[T]`, predicates, arithmetic, `Val`, `RawValue`),
`funcs.go` (`Func`, `Keyword`, `Cast`, scalar wrappers, aggregates + modifiers),
`window.go` (window spec, frames, window functions), `case.go` (`Case[T]`),
plus `pg|mysql|sqlite|oracle/funcs.go` for dialect "now" wrappers.
`catalog/constructs.json` tracks implemented vs planned entries.

## 6. Dialect capabilities — single source of truth

- Code: `features.go` → `featureSupport` (dialect × feature → `native` / `emulated` / `unsupported`).
- Programmatic: `squill.SupportMatrix()`, `squill.SupportMatrixMarkdown()`, `d.Support(f)`.
- Human docs: README "Dialect support matrix" (generated, test-enforced sync);
  the Pages landing page and catalog page (auto-generated by `cmd/site` from
  `SupportMatrix()` + `catalog/`); `docs/adding-a-dialect.md`.
- Adding a query difference: add a `Feature`, fill every dialect cell, branch in
  the node, extend `TestSupportLevelsMatchBehavior`, regenerate README.

## 7. Exec layer (`squill/exec`)

| API | Status | Notes |
|---|---|---|
| `exec.Exec(ctx, r, stmt)`, `exec.Query`, `exec.QueryRow` | ✅ | `r` = `*sql.DB` / `*sql.Conn` / `*sql.Tx` via `Runner` / `RowQuerier` |
| `exec.WithTx(ctx, db, fn)`, `exec.WithTxOptions(ctx, db, opts, fn)` | ✅ | commit on nil; rollback on error/panic; panic re-raised |
| `Tx.Exec/Query/QueryRow(ctx, stmt)` | ✅ | same as package funcs on the transaction |
| `Tx.Savepoint(ctx, name)`, `Tx.RollbackTo(ctx, name)` | ✅ | name validated as identifier |
| `Fetch[T]`, struct scanning, batch | — | 🧭 planned |

## 8. Where to update what

| Change | Files to touch |
|---|---|
| New feature / emulation | `features.go`, node file, `features_internal_test.go` (`dialectID` list), `features_test.go`, `rawsql_test.go` if placeholder changed, README (regen), `docs/reference.md`; Pages matrix auto-updates from `features.go` |
| New dialect | `features.go` (id, matrix row, `BuiltinDialects`), `dialect.go` (or `dialect_<name>.go`), `<name>/<name>.go`, tests (`factories()`, pagination, features, raw), README (regen), `docs/reference.md`, `docs/adding-a-dialect.md`; Pages matrix/columns auto-update |
| New statement / clause / expression | new root file, `DB` factory, `Statement` assertion, tests, `docs/reference.md`; flip the matching entry in `catalog/constructs.json` to `implemented` (Pages catalog/pills/backlog auto-update on push) |
| New exec API | `exec/*.go`, `exec/exec_test.go`, `docs/reference.md` §7, README exec section |
| New doc/template | `AGENTS.md` links if appropriate |
| Security-relevant API | `docs/security.md` + tests (quoting, placeholder mismatch, whitelist guidance) |
| Coverage/test layers | `docs/reference.md` §10; Pages coverage cards are generated from `coverage.out` on every deploy |
| Pages layout/content | `cmd/site/templates/*.html` + `cmd/site` data builders (never commit generated `_site` HTML) |

## 9. Security

See [`docs/security.md`](security.md): value vs identifier vs syntax positions,
whitelisting dynamic choices, `Raw`/`RawSQL` rules, LIKE escaping, emulation
caveats, logging/PII, review checklist.

## 10. Test & coverage map

Measure: `go test ./... -coverprofile=coverage.out` then `go tool cover -func=coverage.out`.
Remember: this is **statement coverage of implemented code**, not "all possible
queries". Combinatorial assurance comes from the matrices layered on top.

Live artifacts are built into `_site/` by the Pages workflow
(`.github/workflows/pages.yml`) on every push to `main`:

- `index.html` — coverage cards parsed from `coverage.out`, surface progress from
  `catalog/constructs.json`, dialect matrix from `features.go`
- `catalog.html` — full construct + function-inventory dashboard
- `coverage.html` / `coverage.txt` — `go tool cover -html` / `-func` output of
  the same `coverage.out`

Nothing generated is committed (`_site/` is gitignored). Local preview:
`go test ./... -count=1 -coverprofile=coverage.out` then
`go run ./cmd/site -out _site -coverage coverage.out`.

| Layer | What it proves | Where |
|---|---|---|
| Unit / golden SQL per dialect | expected SQL + args for each node | `squill_test.go`, `rawsql_test.go`, `agg_window_test.go` |
| Feature matrix completeness | every dialect × every `Feature` declared | `features_internal_test.go` |
| Feature behavior | rendered output matches `native`/`emulated`/`unsupported` for all 5 dialects × every `Feature` | `features_test.go` |
| Dialect pagination matrix | limit / offset / both across 5 dialects (and Oracle 11g ROWNUM wrap) | `TestPaginationPerDialect` |
| README sync | generated matrix matches `featureSupport` | `TestREADMESupportMatrixInSync` |
| Exec / tx | exact driver call log: BEGIN/COMMIT/ROLLBACK, panic rollback, savepoints, injection-name rejection | `exec/exec_test.go` (fake `database/sql/driver`, zero deps) |

Coverage numbers are not stored in this document (they would go stale): the
landing page cards are computed from `coverage.out` on every deploy and the full
per-function breakdown is in the generated `coverage.txt`. Statement coverage
counts implemented code only; dialect wrapper packages report 0% because tests
call them from the root package.

Planned layers for "real query" confidence:

1. Golden corpus: one canonical query per statement × dialect snapshot file
   (SELECT with joins/CTE/subquery/union/window, DML with returning, etc.).
2. Round-trip integration tests against real engines (Docker PG/MySQL/SQLite/
   Oracle XE) in CI matrix — later, opt-in, never required for core unit tests.
3. Fuzz/property tests: builder composition never panics; placeholder count
   equals arg count; `WHERE` parentheses precedence preserved.
4. Codegen (`cmd/squill-gen`) golden snapshots from a schema fixture.
