# squill reference — public surface map

This is the map of everything squill exposes, grouped the way you write SQL:
**statements** (the outside: `SELECT`, `INSERT`, `UPDATE`, `DELETE`, ...) →
**clauses** (`WHERE`, `GROUP BY`, `HAVING`, `ORDER BY`, ...) → **expressions /
predicates** → **functions / aggregates** (planned).

Legend: ✅ available today · 🧭 planned / designed, not implemented.

> Keep this file in sync whenever public API changes. `AGENTS.md` requires it.
> **Live progress** is tracked construct-by-construct in `catalog/constructs.json`
> and published to <https://denisaditya0.github.io/squill/catalog.html> (generated
> by `go run ./cmd/catalog`; CI runs `-check`). Harvested function inventories
> live in `catalog/functions/` (see `catalog/SOURCES.md`). The tables below are
> the human-readable reference; the catalog is the source for progress counts.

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

| Kind | API | Status | Notes |
|---|---|---|---|
| Table | `T(name)` / `NewTable(name)`, `t.As(alias)`, `t.Col(name)`, `t.Name()`, `t.Alias()` | ✅ | aliases use `AS` except Oracle |
| Typed field | `NewField[T](table, "col")` | ✅ | `T` checks values of predicates |
| Field value predicates | `Eq`, `Ne`, `Gt`, `Gte`, `Lt`, `Lte` | ✅ | bind `T` value |
| Column comparisons | `EqField`, `NeField`, `EqExpr` | ✅ | joins / correlated subqueries |
| Nullability | `IsNull`, `IsNotNull` | ✅ | |
| Pattern | `Like(pattern)`, `ILike(pattern)` | ✅ | `ILIKE` native on PG, `LOWER() LIKE LOWER()` elsewhere |
| Sets | `In(vals...)`, `NotIn(vals...)`, `InQuery(q)`, `NotInQuery(q)` | ✅ | empty `In` → `1 = 0`; empty `NotIn` → `1 = 1` |
| Subqueries | `Exists(q)`, `NotExists(q)`, `Subquery(q, alias)` | ✅ | |
| Boolean combinators | `And(...)`, `Or(...)`, `Not(...)` | ✅ | `nil` skipped; `And/Or` with no args → `nil`; nested `Or` auto-parenthesised |
| Ordering terms | `Asc(e)`, `Desc(e)`, `.NullsFirst()`, `.NullsLast()` | ✅ | |
| Aliasing | `As(x, alias)` | ✅ | |
| Raw expression | `Raw(sql, args...)` | ✅ | `?` placeholders, `??` escape, arg mismatch = error |
| Inline literals | `bindVal` only via predicates; no public literal helper | ✅ | values always bound |
| `CASE WHEN ... THEN ... ELSE ... END` | — | 🧭 planned | root `case.go`, see brainstorm |
| `CAST` | — | 🧭 planned | `CAST(x AS type)` everywhere, optional PG `::` |
| Row values / tuples, `ANY/ALL`, `BETWEEN` | — | 🧭 planned | |

## 5. Functions, aggregates, window — 🧭 planned

Design summary (not implemented yet):

| Category | Planned API | Notes |
|---|---|---|
| Generic function | `Func[T](name string, args ...any) Value[T]` | name validated as identifier/dotted path; result composable |
| Typed wrapper | `Value[T]` | same predicates as fields (`Eq/Gt/In/...`, `Asc/Desc`, `As`) so `HAVING count(*) > 5` works |
| Curated per dialect | `pg/funcs.go`, `mysql/funcs.go`, ... | `pg.Now() Value[time.Time]`, `pg.Count(...) Value[int64]`, `pg.Coalesce[T]`, `pg.Lower`, `oracle.Sysdate` |
| Aggregates | `Count`, `CountDistinct`, `CountStar`, `Sum[T]`, `Avg[T]`, `Min[T]`, `Max[T]` | `.Distinct()`, `.OrderBy(...)`, `.Filter(cond)` (native on PG/SQLite, emulated with `CASE` on MySQL/Oracle), `.WithinGroup(...)` |
| Window functions | `.Over(PartitionBy(...), OrderBy(...), frame)` | `RowNumber`, `Rank`, `DenseRank`, `Lead`, `Lag`; frames: `RowsBetween`, `RangeBetween`, unbounded/current/preceding/following |
| Dialect features to add | `FeatureFilterClause`, `FeatureAggOrderBy`, `FeatureWithinGroup`, `FeatureWindowFrameGroups`, ... | each goes through the normal feature playbook |

Where this will live: `value.go` (Value[T] + shared predicates), `funcs.go`
(Func/aggregates/filter/window), `case.go`, `cast.go`, plus function catalogs
in the dialect subpackages. This section becomes concrete API docs as it lands.

## 6. Dialect capabilities — single source of truth

- Code: `features.go` → `featureSupport` (dialect × feature → `native` / `emulated` / `unsupported`).
- Programmatic: `squill.SupportMatrix()`, `squill.SupportMatrixMarkdown()`, `d.Support(f)`.
- Human docs: README "Dialect support matrix" (generated, test-enforced sync);
  `docs/index.html` (syntax details); `docs/adding-a-dialect.md`.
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
| New feature / emulation | `features.go`, node file, `features_internal_test.go` (`dialectID` list), `features_test.go`, `rawsql_test.go` if placeholder changed, README (regen), `docs/reference.md`, `docs/index.html` |
| New dialect | `features.go` (id, matrix row, `BuiltinDialects`), `dialect.go` (or `dialect_<name>.go`), `<name>/<name>.go`, tests (`factories()`, pagination, features, raw), README (regen), `docs/reference.md`, `docs/index.html`, `docs/adding-a-dialect.md` |
| New statement / clause / expression | new root file, `DB` factory, `Statement` assertion, tests, `docs/reference.md`, README "What's inside", `docs/index.html`; flip the matching entry in `catalog/constructs.json` to `implemented` and run `go run ./cmd/catalog` (commit `docs/catalog.html`) |
| New exec API | `exec/*.go`, `exec/exec_test.go`, `docs/reference.md` §7, README exec section, `docs/index.html` |
| New doc/template | `AGENTS.md` links if appropriate |
| Security-relevant API | `docs/security.md` + tests (quoting, placeholder mismatch, whitelist guidance) |
| Coverage/test layers | `docs/reference.md` §10 + `docs/index.html` coverage section (numbers snapshot) |

## 9. Security

See [`docs/security.md`](security.md): value vs identifier vs syntax positions,
whitelisting dynamic choices, `Raw`/`RawSQL` rules, LIKE escaping, emulation
caveats, logging/PII, review checklist.

## 10. Test & coverage map

Measure: `go test ./... -coverprofile=coverage.out` then `go tool cover -func=coverage.out`.
Remember: this is **statement coverage of implemented code**, not "all possible
queries". Combinatorial assurance comes from the matrices layered on top.

Live artifacts (published with GitHub Pages on every push to `main`):
<https://denisaditya0.github.io/squill/coverage.html> (line-by-line HTML from
`go tool cover -html`) and `/coverage.txt` (`go tool cover -func` table). Both
are generated by `.github/workflows/pages.yml`; they are gitignored, not committed.

| Layer | What it proves | Where |
|---|---|---|
| Unit / golden SQL per dialect | expected SQL + args for each node | `squill_test.go`, `rawsql_test.go` |
| Feature matrix completeness | every dialect × every `Feature` declared | `features_internal_test.go` |
| Feature behavior | rendered output matches `native`/`emulated`/`unsupported` for all 5 dialects × 7 features | `features_test.go` |
| Dialect pagination matrix | limit / offset / both across 5 dialects (and Oracle 11g ROWNUM wrap) | `TestPaginationPerDialect` |
| README sync | generated matrix matches `featureSupport` | `TestREADMESupportMatrixInSync` |
| Exec / tx | exact driver call log: BEGIN/COMMIT/ROLLBACK, panic rollback, savepoints, injection-name rejection | `exec/exec_test.go` (fake `database/sql/driver`, zero deps) |

Snapshot on 2026-12-21: `squill` 78.6%, `squill/exec` 85.7%, total 74.6%
(statement coverage; dialect wrapper packages show 0% because tests call them
from the root package). Known untested/thin spots: `Col` predicates path,
`Update/Delete` `.With(...)` chains, `Delete.Returning`, `Gt/Gte/Lt/Lte/Like/NeField/EqExpr`
predicates, `Table.Name/Alias`, `UnsupportedError.Error`, several emulated/
unsupported edge branches.

Planned layers for "real query" confidence:

1. Golden corpus: one canonical query per statement × dialect snapshot file
   (SELECT with joins/CTE/subquery/union/window, DML with returning, etc.).
2. Round-trip integration tests against real engines (Docker PG/MySQL/SQLite/
   Oracle XE) in CI matrix — later, opt-in, never required for core unit tests.
3. Fuzz/property tests: builder composition never panics; placeholder count
   equals arg count; `WHERE` parentheses precedence preserved.
4. Codegen (`cmd/squill-gen`) golden snapshots from a schema fixture.
