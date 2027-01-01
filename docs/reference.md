# squill reference — public surface map

This is the map of everything squill exposes, grouped the way you write SQL:
**statements** (the outside: `SELECT`, `INSERT`, `UPDATE`, `DELETE`, ...) →
**clauses** (`WHERE`, `GROUP BY`, `HAVING`, `ORDER BY`, ...) → **expressions /
predicates** → **functions / aggregates / window functions** (all tracked
constructs implemented: 100% of the catalog).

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
| Factory introspection: `db.Dialect()`, `db.Supports(f)` (native only, same as `Dialect.Supports`; use `db.Dialect().Support(f)` for native/emulated/unsupported) | `select.go` | ✅ |
| Custom dialect builder: `NewDialect(name).Quote/Placeholder/Pagination/Features/Types/...`.Build() | `custom.go` | ✅ | validated configuration; missing feature cells or unmapped types fail closed; optional capability setters mirror the built-in hooks, including `PaginationTies`, `ParamBudgets`, regex style, null-safe equality, `DROP INDEX ... ON table` and backslash-unsafe literals; native ties/regex cells require their hooks at `Build` |
| Derived dialect builder: `DeriveDialect(base).Name(...).Functions(...).Build()` | `custom.go` | ✅ | copies a built-in or `NewDialect` base into a new instance (base never mutated), inherits every base hook, accepts user-defined function cells and overrides, renames display-only via `Name`, rejects re-derivation; see *Function matrix* below |
| Literal SQL rendering: `stmt.ToRawSQL()`, `squill.ToRawSQL(stmt)`, `squill.RawSQLer` | `statement.go`, `dialect.go` | ✅ | inlines bound values as dialect literals for text-only transports/logging/replay; `Statement` unchanged (optional interface; custom statements fail closed); fail closed per value kind; see *Literal SQL rendering* below |
| Capability matrix: `squill.SupportMatrix()`, `SupportMatrixMarkdown()`, `AllFeatures` | `features.go` | ✅ |

## 2. Statements (top-level builders — the "outside")

Every statement renders to `(sql, args)` via `ToSQL()` and satisfies
`squill.Statement` (used by `squill/exec`). A builder that was never attached to
a DB (a zero value) returns an error naming the missing dialect instead of
panicking.

Every built-in builder also has `ToRawSQL() (string, error)`, exposed through the
optional `squill.RawSQLer` interface and the `squill.ToRawSQL(stmt)` helper
(`Statement` itself is unchanged, so external implementations keep compiling
and fail closed with an error). It renders the same statement with bound values
inlined as dialect literals, for text-only transports, `EXPLAIN`, logging and
replay; it is not a replacement for `ToSQL` on bind-capable transports:

- **Supported value kinds:** `nil` -> `NULL`; bool -> `TRUE`/`FALSE` where
  `FeatureBoolLiteral` is native (PostgreSQL/MySQL/SQLite; Oracle fails
  closed); signed/unsigned integers -> decimal; `float32`/`float64` -> shortest
  round-trip decimal (`NaN`/`±Inf` fail closed); `string` -> dialect string
  literal (quote doubling; MySQL also doubles backslash and rejects non-ASCII;
  PostgreSQL rejects backslash; NUL rejected everywhere); `[]byte` ->
  dialect binary literal (PostgreSQL `E'\\x..'::bytea`, MySQL/SQLite `X'..'`,
  Oracle `HEXTORAW('..')`; a nil slice renders `NULL`; `[]byte{}` renders the
  empty literal). `time.Time`, other slices, structs, `driver.Valuer` and custom
  types fail closed in this first slice.
- **Errors** name the argument position and Go type (never the value), return
  no partial SQL, and point at `ToSQL` with a bind-capable transport.
- **Shared binds** (`Param`, `OptionalEq`, ...) inline the value at every
  occurrence instead of emitting a placeholder.
- **Budgets:** literal mode has no bound parameters, so the statement bind
  budget is not applied; the IN-list expression cap still applies, and Oracle's
  64 KB statement-text limit is enforced with an error naming
  `InsertBuilder.Chunked` / `InChunked`. `NewDialect` dialects and external
  `Dialect` implementations have no writer and fail closed; a `DeriveDialect`
  copy inherits the base's verified writer. Built-in dialect data owns the
  per-dialect literal spelling; there is no user-supplied literal writer hook.
  See [`security.md` §10](./security.md#10-literal-sql-rendering-torawsql) for
  the complete literal-writer failure-closed per-value-kind rules.

```go
sql, err := pg.Select(usersID).From(users).
    Where(usersName.Eq("o'brien")).ToRawSQL()
// SELECT "users"."id" FROM "users" WHERE "users"."name" = 'o''brien'
```

| Statement | Factory | Status | Notes |
|---|---|---|---|
| `SELECT` | `db.Select(cols...)` / `db.SelectFrom(t)` | ✅ | `cols` = typed fields, `Raw`, `As(...)`, `Subquery`, or raw string; empty = `SELECT *` |
| `INSERT` | `db.InsertInto(t)`, `db.ReplaceInto(t)` | ✅ | `.Columns(...)`, `.Values(...)` (repeatable), `.Ignore()` (MySQL `INSERT IGNORE`, SQLite `INSERT OR IGNORE`), `.OnConflict(...)` upsert (+ `.Where(...)` conditional update), `.Returning(...)`, `.With(...)`; `ReplaceInto` is MySQL `REPLACE INTO` / SQLite `INSERT OR REPLACE` (`FeatureReplaceInto`) |
| `UPDATE` | `db.Update(t)` | ✅ | `.Set(col, val)`, `.Where(...)`, `.Returning(...)`, `.With(...)` |
| `DELETE` | `db.DeleteFrom(t)` | ✅ | `.Where(...)`, `.Returning(...)`, `.With(...)` |
| `UNION` / `UNION ALL` / `INTERSECT` / `EXCEPT` (+ `ALL` variants) | `db.Union`, `db.UnionAll`, `db.Intersect`, `db.Except`, `db.IntersectAll`, `db.ExceptAll` (+ chaining) | ✅ | `.OrderBy`, `.Limit`, `.Offset`, `.With`, `.Parenthesized()` (PG/MySQL/Oracle; SQLite unsupported); MySQL 8.0.31+/SQLite 3.39+ for `INTERSECT`/`EXCEPT`; `INTERSECT ALL`/`EXCEPT ALL` PG/MySQL only (`FeatureSetOpAll`); Oracle renders `EXCEPT` as `MINUS` (`FeatureExcept` emulated) |
| `VALUES` statement | `db.Values(rows...)` | ✅ | PG/SQLite `VALUES (...), (...)`; MySQL emulated `VALUES ROW(...), ROW(...)`; Oracle unsupported |
| Raw SQL command | `db.RawSQL(sql, args...)` / `pg.RawSQL(...)` | ✅ | `?` placeholders rewritten per dialect; `??` literal `?` |
| `WITH` / `WITH RECURSIVE` | `db.With(name, q)` / `db.WithRecursive(name, q)` + `.With(ctes...)` on any statement | ✅ | `.Columns(...)`, `.Ref()` for FROM; `.Materialized()`/`.NotMaterialized()` on PG/SQLite; Oracle omits `RECURSIVE`; `.SearchDepthFirst/SearchBreadthFirst(by, set)` (`FeatureCTESearch`) and `.Cycle(by, set, to, def)`/`.CycleUsing(path)` (`FeatureCTECycle`/`FeatureCTECycleUsing`) on PG 14+/Oracle; MySQL/SQLite `*UnsupportedError` |
| `CREATE TABLE` | `db.CreateTable(t)` | ✅ | columns with logical `Type`, inline `NotNull/PrimaryKey/Unique/Default/DefaultExpr/Identity/GeneratedAs(expr)`, `IfNotExists`, `Temporary()` (`CREATE TEMPORARY TABLE`, Oracle `CREATE GLOBAL TEMPORARY TABLE`); table-level `PrimaryKey(cols...)`, `Unique(cols...)`, `ForeignKey(cols, refTable[, refCols...]).OnDelete/OnUpdate(action)`, `Check(cond)` (after columns use `.Table()` or keep the builder). Generated columns render `STORED` (PG/MySQL/SQLite) or `VIRTUAL` (Oracle). Referential actions are whitelisted (`CASCADE`, `RESTRICT`, `SET NULL`, `SET DEFAULT`, `NO ACTION`). |
| `CREATE TABLE AS` | `db.CreateTableAs(t, query).Temporary().Columns(cols...)` | ✅ | `CREATE TABLE t [(cols)] AS SELECT ...`; query placeholders/args are shared with the outer statement |
| `CREATE INDEX` | `db.CreateIndex(name).On(table).Columns(cols...).Expressions(exprs...).Descend(cols...).Include(cols...).Using(method).Concurrently().Using(method).Concurrently().Unique().IfNotExists().Where(cond...)` | ✅ | expression indexes on all built-in dialects (MySQL double-parens its key parts); `DESC` key parts all dialects; `INCLUDE` PostgreSQL only (`FeatureIndexInclude`); `USING` PG/MySQL (`FeatureIndexUsing`), `CONCURRENTLY` PostgreSQL only (`FeatureIndexConcurrently`); `USING` PG/MySQL (`FeatureIndexUsing`), `CONCURRENTLY` PostgreSQL only (`FeatureIndexConcurrently`); `IF NOT EXISTS` and partial `WHERE` native PG/SQLite only |
| `DROP INDEX` | `db.DropIndex(name).IfExists().On(table)` | ✅ | `IF EXISTS` PG/SQLite only; MySQL requires `.On(table)` (`DROP INDEX name ON table`); names accept a `schema.index` path except MySQL |
| `DROP TABLE` / `TRUNCATE` | `db.DropTable(t).IfExists()`, `db.Truncate(t)` | ✅ | `DROP TABLE IF EXISTS` PG/MySQL/SQLite (Oracle unsupported); `TRUNCATE` PG/MySQL/Oracle (SQLite unsupported) |
| `ALTER TABLE` | `db.AlterTable(t).AddColumn(name, type, opts...)/DropColumn/DropColumnIfExists/RenameColumn/AlterColumn(name, type)/ColumnDefault/ColumnDefaultExpr/DropColumnDefault/SetNotNull/DropNotNull/AddUnique/AddCheck/AddForeignKey/DropConstraint/RenameTable` | ✅ | single action on any dialect; multi-action PG/MySQL only (PG cannot combine a rename with other actions); type/default/not-null Oracle renders `MODIFY (...)`, MySQL `MODIFY COLUMN` (MySQL replaces the whole column definition, so re-specify nullability/defaults); `DropConstraint` PG/Oracle (MySQL needs a constraint kind); full support matrix per `FeatureAlter*` |
| Views | `db.CreateView(name, query).OrReplace().IfNotExists().Columns(cols...).WithCheckOption()`, `db.DropView(name).IfExists()` | ✅ | `OR REPLACE` PG/MySQL/Oracle; `CREATE VIEW IF NOT EXISTS`/`DROP VIEW IF EXISTS` SQLite (+ PG/MySQL for `DROP VIEW IF EXISTS`); `WITH CHECK OPTION` PG/MySQL/Oracle (`FeatureViewCheckOption`); Oracle lacks `IF EXISTS` (`*UnsupportedError`) |
| Sequences | `db.CreateSequence(name).Start(n).IncrementBy(n).MinValue(n).MaxValue(n).Cache(n).Cycle()`, `db.DropSequence(name).IfExists()` | ✅ PG/Oracle | MySQL/SQLite `*UnsupportedError`; Oracle requires `MaxValue()` when `Cycle()` (renders an error instead of SQL that fails); `DROP SEQUENCE IF EXISTS` PG only | `NextVal`/`CurrVal` render `nextval('s')`/`currval('s')` (PG) or `"s".NEXTVAL`/`"s".CURRVAL` (Oracle) (`FeatureSequenceValues`). `NextVal`/`CurrVal` render `nextval('s')`/`currval('s')` (PG) or `"s".NEXTVAL`/`"s".CURRVAL` (Oracle) (`FeatureSequenceValues`).
| Schemas | `db.CreateSchema(name).IfNotExists()`, `db.DropSchema(name).IfExists().Cascade()` | ✅ PG/MySQL | `CREATE/DROP SCHEMA`; `IF [NOT] EXISTS` PG/MySQL; `CASCADE` PG only; SQLite/Oracle `*UnsupportedError` |
| Upsert | `Insert.OnConflict(target...)` → `.DoUpdate(cols...)`, `.DoUpdateSet(Assign(...))`, `.DoNothing()`; `.OnConflict().OnConstraint(name)`; `.Where(conds...)` after DoUpdate | ✅ | PG/SQLite `ON CONFLICT`; MySQL `ON DUPLICATE KEY UPDATE`; Oracle rewritten to `MERGE`; conditional `WHERE` and `ON CONSTRAINT` per matrix (`FeatureUpsertUpdateWhere`, `FeatureUpsertOnConstraint`) |
| Transaction control (`BEGIN`, `COMMIT`, ...) | not AST — `squill/exec` | ✅ | `exec.WithTx`; savepoints via `Tx.Savepoint/RollbackTo` |
| Statement kind | `StatementKindOf(stmt)` → `StatementKind` (`KindSelect`, `KindInsert`, `KindUpdate`, `KindDelete`, `KindDDL`, `KindUnknown`); `kind.ReadOnly()` | ✅ | classifies a built statement for read/write routing without parsing SQL; CTEs promote a write or unknown body, `RawSQL`/custom statements are `KindUnknown`, and only `KindSelect` is read-only |

## 3. Clauses

### SELECT
| Clause | Method(s) | Status | Notes |
|---|---|---|---|
| Projections | `Select`, `Columns`, `As(expr, alias)`, `AsOutput[T](expr, alias)` | ✅ | typed fields, `Raw`, strings, subqueries |
| `DISTINCT` | `Distinct()` | ✅ | |
| `FROM` | `From(tables...)` | ✅ | `*Table`, `Subquery(q, alias)`, raw string |
| Joins | `InnerJoin`, `LeftJoin`, `RightJoin`, `FullJoin`, `CrossJoin` (+ `*JoinUsing(target, cols...)`, `NaturalJoin`, `NaturalLeftJoin`, `NaturalRightJoin`, `NaturalFullJoin`) | ✅ | `(target, on...)`; `on` = Expr / string / nil, ANDed; `USING (cols)` quotes identifiers; `NATURAL` joins supported by all built-in dialects; right/full follow their feature cells; unsupported → `*UnsupportedError` |
| `WHERE` | `Where(conds...)` | ✅ | conds ANDed, `nil` skipped; empty → no `WHERE` |
| `GROUP BY` | `GroupBy(exprs...)` | ✅ | |
| `GROUP BY` extensions | `Rollup(exprs...)`, `Cube(exprs...)`, `GroupingSets([]any{...})` | ✅ | Rollup: PG/MySQL/Oracle; Cube & GroupingSets: PG/Oracle; SQLite unsupported |
| `HAVING` | `Having(conds...)` | ✅ | ANDed, `nil` skipped |
| `ORDER BY` | `OrderBy(terms...)` | ✅ | `Asc/Desc(...)`, `.NullsFirst()`, `.NullsLast()` (emulated on MySQL) |
| `LIMIT` / `OFFSET` | `Limit(n)`, `Offset(n)` | ✅ | `uint64`; `LIMIT`+`OFFSET` is native everywhere. `OFFSET` without `LIMIT` is `FeatureOffsetOnly`: native on PostgreSQL and Oracle 12c+ (bare `OFFSET n` / `OFFSET n ROWS`), emulated on MySQL (`LIMIT 18446744073709551615 OFFSET n`), SQLite (`LIMIT -1 OFFSET n`) and Oracle 11g (ROWNUM subquery wrap); `SupportNone` dialects fail closed with `*UnsupportedError` |
| `FETCH ... WITH TIES` | `WithTies()` | ✅ PG 13+/Oracle 12c+ | replaces LIMIT with `FETCH FIRST n ROWS WITH TIES` (OFFSET becomes `OFFSET n ROWS`); requires `Limit()` and `OrderBy()`; cannot combine with row locking (Oracle rejects it); other dialects → `*UnsupportedError` |
| `DISTINCT ON` | `DistinctOn(exprs...)` | ✅ PG only | other dialects → `*UnsupportedError`; cannot combine with `Distinct()` |
| Row locking | `ForUpdate()`, `ForShare()`, `ForNoKeyUpdate()`, `ForKeyShare()`, `ForUpdateOf(targets...)`, `.SkipLocked()`, `.NoWait()`, `.Wait(n)` | ✅ | appended after LIMIT/OFFSET/FETCH; `FOR UPDATE` PG/MySQL/Oracle (SQLite unsupported); `FOR SHARE` PG/MySQL; `FOR NO KEY UPDATE`/`FOR KEY SHARE` PG only; `ForUpdateOf` takes tables/aliases on PG/MySQL (8.0.22+) and columns on Oracle (`Field`/`Col`), defaulting to `ForUpdate()` when no mode is set; targets render unqualified (both servers reject schema qualifiers in `OF`); `Wait(n)` is Oracle-only (`FOR UPDATE WAIT n`); the wait modifiers require a lock mode |
| `LATERAL` | `Lateral(q, alias)` used in `From`/`Join` (e.g. `CrossJoin(Lateral(sub, "x"))`) | ✅ | PostgreSQL/MySQL only; Oracle/SQLite `*UnsupportedError` |
| `QUALIFY` | — | 🧭 planned | |

### INSERT / UPDATE / DELETE
| Clause | Method(s) | Status | Notes |
|---|---|---|---|
| Target | `InsertInto(t)`, `Update(t)`, `DeleteFrom(t)` | ✅ | table/raw |
| Columns | `Insert.Columns(...)` | ✅ | |
| Values | `Insert.Values(...)` | ✅ | non-Expr = bound value; `Raw(...)` for expressions |
| Assignments | `Update.Set(col, val)` | ✅ | non-Expr = bound; `Raw("credits + ?", 1)` for expressions |
| Typed assignments | `f.Assign(v)`, `f.AssignExpr(expr)`, `f.ExcludedAssign()`; `Update.Assign(...)`, `Insert.Row(...)`, `OnConflictFields(fields...)`, `DoUpdateFields(fields...)`, `ExcludedField(f)` | ✅ | field-built `Assignment` (column from the field, value bound + checked-domain validated); single-table UPDATE matches `Set(f.Name(), v)`, MySQL `UPDATE ... JOIN` qualifies from the field's table/alias; `Row` derives and validates the column list; zero/derived fields fail closed at `ToSQL` |
| Conditions | `Update.Where`, `Delete.Where` | ✅ | ANDed, `nil` skipped |
| Insert from select | `Insert.FromSelect(q)` | ✅ | `INSERT INTO t (cols) SELECT ...`; cannot combine with `Values`/`OnConflict` |
| Default values | `Insert.DefaultValues()` | ✅ | PG/SQLite `DEFAULT VALUES`; MySQL emulated `() VALUES ()`; Oracle → `*UnsupportedError` |
| `UPDATE ... FROM` | `Update.From(tables...)` | ✅ | PostgreSQL/SQLite only; others `*UnsupportedError` |
| `UPDATE ... JOIN` | `Update.Join(target, on...)` | ✅ MySQL only | multi-table update; `Set("table.col", v)` quotes qualified columns per part; others `*UnsupportedError` |
| `DELETE ... USING` | `Delete.Using(tables...)` | ✅ | PostgreSQL only; others `*UnsupportedError` |
| Output | `.Returning(exprs...)` | ✅ / 🧭 | PG + SQLite native; MySQL/Oracle → `*UnsupportedError`; renders columns unqualified (`RETURNING "id"`) |
| Upsert | `Insert.OnConflict(target...)` → `.DoUpdate(cols...)`, `.DoUpdateSet(Assign(...))`, `.DoNothing()` | ✅ | see upsert notes below |
| Multi-row insert | repeat `.Values(...)` | ✅ | native on PG/MySQL/SQLite; Oracle emulated as `INSERT ALL ... SELECT 1 FROM DUAL` |
| Batching | `Insert.Chunked(rowsPerChunk)` | ✅ | splits a multi-row INSERT into statements that fit the dialect bind budget, repeating the column list; `rowsPerChunk <= 0` derives it from the budget; refuses `RETURNING`, `WITH`, `FromSelect`, `DefaultValues` |
| Bind budget | enforced at `ToSQL` | ✅ | over-budget statements fail closed with the limit and the remedy (`Chunked`, `InChunked`); see *Parameter budgets* below |

Upsert notes (`upsert.go`):

- `DoUpdate("name", "updated_at")` copies from the incoming row; `DoUpdateSet(Assign("hits", Add(Excluded[int64]("hits"), Val(int64(1)))), ...)` allows expressions/binds. `Excluded[T](col)` renders
  `EXCLUDED."col"` (PG/SQLite), `new_row.col` (MySQL), `sqlb_s."col"` (Oracle MERGE source).
- PostgreSQL/SQLite: `ON CONFLICT (target...) DO UPDATE SET ...` / `DO NOTHING`; `DoUpdate` requires target columns; `DoNothing` target optional; `RETURNING` works.
- MySQL: `INSERT ... VALUES (...), (...) AS new_row ON DUPLICATE KEY UPDATE ...`; conflict target is ignored (any unique key triggers update); `DoNothing` → `*UnsupportedError` (`FeatureUpsertDoNothing`); `RETURNING` unsupported.
- Oracle: rewritten to `MERGE INTO t sqlb_t USING (SELECT ? AS "c", ... FROM dual [UNION ALL ...]) sqlb_s ON (...)`; requires `Columns`, target columns must be in `Columns`, updating a conflict-target column fails early (ORA-38104), `DoNothing`/`RETURNING` unsupported.
- Conditional update: `.Where(conds...)` on the insert (after `DoUpdate`/`DoUpdateSet`) renders `ON CONFLICT ... DO UPDATE SET ... WHERE ...` on PostgreSQL/SQLite and `WHEN MATCHED THEN UPDATE SET ... WHERE ...` in Oracle `MERGE`. Refer to the existing row with `Existing[T](col)`: it is qualified by the insert target (`"users"."col"`) on PostgreSQL/SQLite (PostgreSQL rejects an unqualified target column as ambiguous with `EXCLUDED`), and renders `sqlb_t."col"` on Oracle. MySQL returns `*UnsupportedError` (`FeatureUpsertUpdateWhere`); combining with `DoNothing` or using `Where` without an upsert fails.
- `OnConflict().OnConstraint("users_email_key")` targets a named constraint on PostgreSQL (`ON CONFLICT ON CONSTRAINT "users_email_key"`; `FeatureUpsertOnConstraint`, other dialects `*UnsupportedError`). Cannot be combined with target columns; works with `DoNothing` too.
- `OnConflict("email").TargetWhere(pred)` adds the partial-index predicate: `ON CONFLICT ("email") WHERE pred DO ...` (PostgreSQL, SQLite; `FeatureUpsertTargetWhere`). Conditions are ANDed and bound; cannot be combined with `OnConstraint`; MySQL/Oracle return `*UnsupportedError`.
- `FeatureUpsert`: native PG/MySQL/SQLite, emulated Oracle; `FeatureUpsertDoNothing`: PG/SQLite native only.
- INSERT rows must match the `Columns` count (`row N has X values but Y columns` error).

#### Parameter budgets and chunking

A server rejects an over-budget statement *after* a successful build, which is
the worst moment to find out. Every built-in dialect declares its limits through
the optional `paramBudget` interface in `dialect.go`: PostgreSQL and MySQL
65,535 bound parameters, SQLite 32,766, Oracle 65,535 plus **1,000 expressions
per `IN` list**. A custom dialect declares the same optional caps with
`NewDialect(...).ParamBudgets(maxParams, maxInList)`, or inherits them through
`DeriveDialect`; without a cap, nothing is blocked.

- `ToSQL` checks the finished statement and fails closed with the limit, the
  actual count and the remedy. It never splits or rewrites a statement: silent
  `IN` → `OR` or row splitting would change the statement the caller asked for.
- `ToRawSQL` skips the bind-parameter budget (it emits no binds), keeps the
  IN-list expression cap, and enforces Oracle's 64 KB literal text limit instead
  (see *Literal SQL rendering* above).
- `Value.InChunked(vals...)` splits at the list budget: 2,500 values render as
  three `OR`ed lists on Oracle and as one list on the other dialects. It refuses
  more than eight lists, because a single Oracle statement is capped at 64 KB.
- `Insert.Chunked(rowsPerChunk)` splits at the statement budget and returns
  `[]Statement` for `exec.ExecBatch`; wrap it in a transaction for atomicity.
- `exec.ExecBatch` executes rendered statements only and does not split them.

### UNION
| Clause | Method | Status |
|---|---|---|
| Branches | `Union(q)`, `UnionAll(q)`, `Intersect(q)`, `Except(q)`, `IntersectAll(q)`, `ExceptAll(q)` | ✅ |
| `Parenthesized` | `Parenthesized()` wraps every branch | ✅ PG/MySQL/Oracle; SQLite `*UnsupportedError` |
| `ORDER BY` / `LIMIT` / `OFFSET` | `OrderBy`, `Limit`, `Offset` | ✅ |
| `WITH` | `With(ctes...)` | ✅ |

## 4. Expressions and predicates

`Field[T]` is an alias for `Value[T]`: every typed expression below shares the
same predicate methods, so `HAVING COUNT(*) > 5` is `CountStar().Gt(int64(5))`.

| Kind | API | Status | Notes |
|---|---|---|---|
| Table | `T(name)` / `NewTable(name)` / `TIn(schema, name)`, `t.InSchema(schema)`, `t.As(alias)`, `t.Col(name)`, `C(name)` / `NewUnqualifiedField[T](name)` (unqualified, for set-returning-function output and single-table statements), `t.Name()`, `t.Schema()`, `t.Alias()` | ✅ | aliases use `AS` except Oracle; schema-qualified tables render `"schema"."table"` and qualify columns as `"schema"."table"."col"` (or the alias when set) |
| Typed value | `Value[T]`, `NewField[T](table, "col")`, `NewValue[T](expr)` | ✅ | `Field[T]` = `Value[T]`; predicates check `T` |
| Typed output alias | `AsOutput[T](expr, alias)` -> `Output[T]` (`.Projection()`, `.Alias()`, `.Name()`) | ✅ | embeds `Value[T]` as a **quoted identifier reference** to the select alias (never expands to the expression: `Select(o)` renders `"alias"`); `Projection()` renders `expr AS "alias"` for the inner SELECT; outer `Where`/`OrderBy` over a single-source derived table replaces `NewUnqualifiedField[any]`; `WHERE`/`HAVING` cannot rely on a select alias on servers that reject it, `GROUP BY` does not resolve to it (PostgreSQL prefers an input column), and multiple sources make it ambiguous (use `SubqueryAs(...).Field[T]`/`CTE.Field[T]`); empty alias and zero value fail closed at `ToSQL` |
| Checked column | `NewFieldChecked[T](table, "col", SQLType)`: `SQLInt2`/`SQLInt4`/`SQLInt8`, `SQLUint8`/`SQLUint16`/`SQLUint24`/`SQLUint32`/`SQLUint64`, `SQLVarchar(n)`, `SQLChar(n)` | ✅ | optional SQL-domain metadata: typed predicates (`Eq`/`Ne`/`Gt`/`Gte`/`Lt`/`Lte`, `In`/`NotIn`/`InChunked`, `Between`/`NotBetween`, `IsDistinctFrom`/`IsNotDistinctFrom`) validate the bound value at `ToSQL` and fail closed naming the column and SQL type (never the bound value); non-integer/non-text values fail closed and unchecked fields are unchanged; `numeric(p,s)` is not modelled |
| Comparison predicates | `Eq`, `Ne`, `Gt`, `Gte`, `Lt`, `Lte` | ✅ | bind `T` value |
| Comparisons | `EqField`, `NeField`, `EqExpr` | ✅ | joins / correlated subqueries / any typed value |
| Range | `Between(lo, hi)`, `NotBetween(lo, hi)` | ✅ | both bounds bound |
| Nullability | `IsNull`, `IsNotNull` | ✅ | |
| Pattern | `Like`, `NotLike`, `ILike`, `NotILike`, `LikeEscape`, `NotLikeEscape`, `ILikeEscape`, `NotILikeEscape` | ✅ | `ILIKE` native on PG, `LOWER() ... LIKE LOWER()` elsewhere. `*Escape` appends `ESCAPE '\'` (dialect-safe literal: `'\\'` on MySQL); build patterns with `EscapeLike(input)` to escape `\`, `%`, `_` |
| Sets | `In(vals...)`, `NotIn(vals...)`, `InChunked(vals...)`, `InQuery(q)`, `NotInQuery(q)` | ✅ | empty `In` → `1 = 0`; empty `NotIn` → `1 = 1`; over the dialect's `IN`-list budget `In` fails closed and `InChunked` splits into `OR`ed lists |
| Subqueries | `Exists(q)`, `NotExists(q)`, `Subquery(q, alias)` | ✅ | `Subquery` for `FROM`/`JOIN` (alias optional); nil subqueries fail at ToSQL with clear errors |
| Scoped handles | `SubqueryAs(q, alias)` → `.Field[T](name)`, `.Alias()`; `CTE.Field[T](name)` | ✅ | alias-qualified handles for `FROM`/`JOIN` and nested reads (`"d"."col"`); the output name is validated against a builder projection or the CTE's `Columns(...)` and fails closed with the available names; `T` is the caller's declaration (no cross-check); `Subquery`/`Ref()` are unchanged; an empty alias fails at `ToSQL`; unqualified rendering stays lenient and documented (no strict mode) |
| Scalar subquery | `Scalar[T](q)` | ✅ | rendered `(SELECT ...)` as a typed `Value[T]`: usable in projections (`As(Scalar[int64](q), "n")`), predicates/arithmetic (`Scalar[int64](q).Gt(5)`, `EqExpr`), `Update.Set`, `Insert.Values`/`RowVals`, `RETURNING`. Correlated subqueries reference outer `Field`s normally |
| Boolean combinators | `And(...)`, `Or(...)`, `Not(...)` | ✅ | `nil` skipped; `And/Or` with no args → `nil`; an `Or` group is parenthesised wherever it sits inside an `AND` chain (WHERE, HAVING, DML `Where`, upsert predicate, partial-index predicate); `Not` always parenthesises its operand |
| Ordering terms | `Asc(e)`, `Desc(e)`, `.NullsFirst()`, `.NullsLast()` | ✅ | |
| Position references | `Ordinal(n)` | ✅ ORDER BY all five; GROUP BY PG/MySQL/SQLite | 1-based select-list position rendered as a validated integer (never SQL text or a bind); `GROUP BY` is gated by `FeatureGroupByOrdinal`, so Oracle returns `*UnsupportedError` there (`n < 1` fails at `ToSQL`) |
| Comparisons against an expression | `.EqExpr`, `.NeExpr`, `.GtExpr`, `.GteExpr`, `.LtExpr`, `.LteExpr`, `.EqField`, `.NeField`, `.IsDistinctFromField`, `.IsNotDistinctFromField` | ✅ | compare a typed column against another column, function or cast without `Op`: `updatedAt.LtExpr(pg.Now())` | | ✅ | |
| Bound value | `Val[T](v)` | ✅ | bound parameter, usable anywhere an `Expr`/`Value[T]` is accepted |
| Shared bind | `Param[T](v)` | ✅ | one value at several positions: numbered dialects (PG/Oracle) reuse `$n`, `?` dialects bind again; per-render state, safe across goroutines |
| Optional filters | `OptionalEq(col, v)`, `OptionalILikePrefix(col, prefix)` | ✅ | empty value renders constant `1 = 1` with no bind (also oracle-safe: `''` is NULL there); non-empty value/prefix is bound (marker reused on numbered dialects, two binds on `?`); prefix is literal (EscapeLike once at construction + `ESCAPE`); a NULL column matches the empty filter but not a real value |
| `NULL` literal | `Null[T]()`, `Case[T].ElseNull()` | ✅ | typed `NULL` keyword with **no** bound argument; `Val[T](nil)` / `Else(nil)` bind a NULL parameter instead (one more arg) |
| Raw expression | `Raw(sql, args...)`, `RawValue[T](sql, args...)` | ✅ | `?` placeholders, `??` escape, arg mismatch = error |
| Arithmetic | `Add`, `Sub`, `Mul`, `Div`, `Mod` (generic over `Number`) | ✅ | renders parenthesised `(a + b)`; pass `Val(...)` for constants |
| Unary / bitwise | `Neg`, `BitNot`, `BitAnd`, `BitOr`, `BitXor`, `ShiftLeft`, `ShiftRight` | ✅ | `Neg` all dialects; bitwise PG/MySQL/SQLite (`FeatureBitwise`), `BitXor` PG (`#`)/MySQL (`^`) only (`FeatureBitwiseXor`); Oracle `*UnsupportedError` |
| `COLLATE` | `Collate(v, "name")` | ✅ PG/MySQL/SQLite | renders `(expr COLLATE "name")` with the collation identifier-quoted; Oracle 12c–21c `*UnsupportedError` (Oracle 23ai added the operator, so the profile stays fail-closed) |
| `AT TIME ZONE` | `AtTimeZone(v, "zone")` | ✅ PG/Oracle | renders `(expr AT TIME ZONE 'zone')`; zone is an escaped code-constant literal (Oracle requires a literal); MySQL/SQLite `*UnsupportedError` |
| `EXTRACT` | `Extract(field, expr)` with `ExtractYear` … `ExtractTimeZoneMn` | ✅ PG/MySQL/Oracle | field is an allowlisted token rendered as `EXTRACT(YEAR FROM expr)`; SQLite `*UnsupportedError` |
| `INTERVAL` literal | `IntervalValue(n, unit)` | ✅ PG/Oracle | `INTERVAL '1' DAY` / `INTERVAL '2' HOUR`; count inlined (`uint64`), unit from the `Interval*` allowlist; MySQL (no interval value expression) and SQLite `*UnsupportedError` |
| `INTERVAL` arithmetic | `SubInterval(anchor, n, unit)`, `pg.Ago` / `oracle.Ago` / `mysql.Ago` | ✅ PG/MySQL/Oracle | renders `(anchor - INTERVAL '1' MINUTE)`; the anchor is an expression, so `pg.Now()` (transaction start), `pg.ClockTimestamp()`, `pg.StatementTimestamp()` and `pg.LocalTimestamp()` pick different clocks; MySQL inlines the count as `INTERVAL 1 MINUTE`; SQLite `*UnsupportedError` |
| `CASE` | `NewCase[T](operand any)` → `.When(cond, result)`, `.Else(v)` | ✅ | nil operand = searched CASE; embeds `Value[T]` (pass `.Value` to helpers like `Sum`) |
| Array subscript | `Index(x, n)` | ✅ PG | renders `(x)[n]`, 1-based; `x` is an expression or bound value (a plain string is **bound**, never raw SQL - pass `Raw` for SQL); the operand is always parenthesised so an aggregate target parses; `n < 1` fails closed |
| `CAST` | `Cast[T](x, "numeric(10,2)")`, `CastType[T](x, squill.Decimal(10, 2))` | ✅ | an `Expr` `x` renders as SQL; any other Go value **including a plain string** is bound (`RAW(s)`/`Raw(s)` for SQL); raw type text validated against a strict type-name pattern; `CastType` renders a logical `Type` per dialect |
| NULL-safe compare | `IsDistinctFrom(v)`, `IsNotDistinctFrom(v)`, `IsDistinctFromField(o)`, `IsNotDistinctFromField(o)` | ✅ | native PG/SQLite (SQLite 3.39+); emulated with NULL checks MySQL/Oracle (bound args repeat in SQL) |
| Boolean tests | `IsTrue(Value[bool])`, `IsFalse(Value[bool])`, `IsUnknown(Value[bool])`, `IsNotUnknown(Value[bool])` | ✅ | `IS TRUE/FALSE`: native PG/MySQL/SQLite, Oracle emulated `= 1` / `= 0`. `IS UNKNOWN`: native PG/MySQL (FeatureIsUnknown), emulated as `IS NULL` / `IS NOT NULL` on SQLite/Oracle |
| Quantified compare | `Any(v, op, sub)`, `All(v, op, sub)`, `Some(v, op, sub)` | ✅ | ops `= <> != < <= > >=`; PG/MySQL/Oracle native; SQLite `*UnsupportedError` |
| Row values | `Row(exprs...)`, `RowVals(vals...)` + `.Eq/.Ne/.Lt/.Lte/.Gt/.Gte/.In/.NotIn/.InQuery/.NotInQuery` | ✅ | PG/MySQL/SQLite; Oracle rejects row-value constructors and operators (`*UnsupportedError`, FeatureRowValues). Empty tuple `In/NotIn` → `1 = 0` / `1 = 1` |

### Nested queries

All builders are single-pass expression nodes, so nesting composes anywhere an
expression is accepted: `Subquery(q, alias)` in `FROM`/`JOIN`, `Scalar[T](q)`
in projections/predicates/SET/VALUES, `InQuery`/`NotInQuery`, `Exists`/
`NotExists`, quantified `Any/All/Some`, tuple `Row(...).InQuery(...)`, derived
tables, set operations and CTEs.

- **Placeholder continuity**: nested queries share the outer render context, so
  `$1`, `$2`, ... / `?` / `:1` continue across outer conditions, CTE bodies,
  paginated subqueries (including multi-level Oracle 11g `ROWNUM` wrapping) and
  set-op branches; args stay in render order.
- **Correlated subqueries**: typed `Field`s from the outer table render their
  qualified names inside the nested query (`EqField`, `Scalar`, `Exists`, ...).
- **`RETURNING` scoping**: the outer `RETURNING` projection renders unqualified
  columns, but any nested subquery inside it re-enables table qualification for
  its own columns and correlations.
- Examples/tests: `nested_test.go` (correlated scalar subqueries, 3-level
  paginated subqueries, CTE + subquery binds, set-op in `IN`, derived-table
  JOIN with a typed alias, subquery in `RETURNING`, nil-subquery errors).

### Copying builders (`Clone`)

`SelectBuilder`, `InsertBuilder`, `UpdateBuilder`, `DeleteBuilder`,
`UnionBuilder`, `ValuesBuilder` and `CTE` expose `Clone()` for template reuse:

```go
base := pg.Default.Select(ID, Name).From(Users).Where(Active.Eq(true))
q := base.Clone().Where(ID.Gt(minID)).OrderBy(squill.Desc(ID)).Limit(25)
```

The clone owns independent clause slices, rows, joins, upsert clause, lock
clause (`ForUpdateOf` targets, lock mode/wait) and
limit/offset values; mutating the clone (`Where`, `OrderBy`, `Limit`, `Values`,
`Set`, `Returning`, `Materialized`, `WithTies`, `ForUpdateOf`, ...) never
changes the original. Expression
nodes stored in clauses are shared — configure `Agg`/`Case`/`WinFn` before
sharing and treat them as immutable (see `docs/security.md` concurrency notes).
Clone `CTE` definitions too if you mutate `.Materialized()`/columns per query.

### Dialect expressions and operators

- **Ownership**: every helper in the `pg`, `mysql`, `sqlite` and `oracle`
  packages is dialect-owned. Rendering one through another dialect's factory
  fails closed with `*squill.DialectMismatchError` naming the helper, owner and
  render dialect (never foreign SQL); the `oracle` package serves both Oracle
  12c and 11g, and a `NewDialect` dialect never matches a built-in helper. A
  derived dialect keeps its base's built-in family for these helpers but gets
  its own instance identity for user-owned helpers. See
  [`dialect-ownership.md`](dialect-ownership.md).
- **Factory mixing**: a statement builder (or CTE/UNION/derived query) nested
  inside another statement must have the same exact dialect identity as the
  render dialect. Mixing `pg.Default` with a derived PostgreSQL dialect, or two
  different derived instances, fails at `ToSQL()`/`ToRawSQL()` with
  `*squill.DialectMismatchError` (`Helper: "nested statement"`) and no SQL;
  two `*DB` values sharing the same dialect value succeed. `Raw` text is opaque
  and carries no origin.
- **`Op(lhs, op, rhs)`** renders `(lhs <op> rhs)` with a validated, code-constant
  operator token (`->>`, `@>`, `~`, `&&`, ...). The token allowlists safe
  operator characters and rejects whitespace, quotes, semicolons and comment
  markers; a non-Expr `rhs` is bound as a parameter. Operands that render
  without their own parentheses (comparisons, `IN`, `LIKE`, `AND`/`OR`, `NOT`,
  `IS NULL`, `IS DISTINCT FROM`) are parenthesised inside `Op`, so
  `Op(iteration.Eq(1), "=", flag)` renders `(("iteration" = $1) = $2)` instead of
  a chained comparison; atomic operands, arithmetic and nested `Op` keep their
  exact SQL. Prefer the helpers below or `RawValue` over calling `Op` directly.
- **Portable regex** (`FeatureRegexMatch`): `RegexMatch(v, pattern)` and
  `RegexNotMatch(v, pattern)` render `(v ~ ?)` / `(v !~ ?)` on PostgreSQL and
  `REGEXP_LIKE(v, ?)` / `NOT REGEXP_LIKE(v, ?)` on MySQL and Oracle; SQLite
  returns `*UnsupportedError`. Pattern is bound. Result is an `Expr` condition
  (use in `WHERE`/`HAVING`; Oracle 11g `REGEXP_LIKE` is not valid in SELECT).
- **PostgreSQL helpers** (`pg`): `JSONGet` (`->`), `JSONGetText` (`->>`),
  `JSONGetIdx` (`->` integer), `JSONPathGet` (`#>`), `JSONPathGetText` (`#>>`),
  `JSONContains` (`@>`), `JSONPathExists` (`?`), `RegexMatch`/`RegexIMatch`/
  `RegexNotMatch`/`RegexNotIMatch` (`~`, `~*`, `!~`, `!~*`), `TextSearchMatch`
  (`@@`). Bound operands get explicit casts (`::text`, `::integer`, `::text[]`,
  `::jsonb`, `::tsquery`); pass `Raw`/`Field` for SQL expressions.
- **MySQL helpers** (`mysql`): `JSONExtract`, `JSONUnquote`, `JSONContains`,
  `JSONOverlaps`, `JSONSet`, `RegexpMatch` (`REGEXP_LIKE`).
- **SQLite helpers** (`sqlite`): `JSONExtract`, `JSONSet`, `JSONType`,
  `JSONValid` (JSON1 functions).
- **Oracle helpers** (`oracle`): `RegexpLike` (pattern bound; condition — use
  in `WHERE`/`HAVING` on 11g), `JSONValue`, `JSONQuery` (JSON functions 12c+;
  Oracle requires a literal path — `ORA-40454` for binds — so the path is
  inlined as an Oracle string literal with `'` doubled and must be a code-level
  constant, never user input).

All helper paths, patterns and values are bound parameters; `Func`-style
helpers render expression arguments as SQL and plain values as parameters.

### Column types (`Type`) and basic `CREATE TABLE`

Logical, dialect-neutral column types (`types.go`); `Dialect.RenderType` maps them per dialect
(single table `typeNames`). `NativeType(sql)` is the validated escape hatch:
the grammar allows an optional schema/domain qualifier, identifier words,
numeric precision/scale, trailing words and array suffixes — e.g. `jsonb`,
`text[]`, `numeric(10,2)[]`, `public.mood`, `timestamp(6) with time zone`.
Dialect-specific type constants live in the dialect packages: `pg.JSONB`,
`pg.JSON`, `pg.INET`, `pg.TSVECTOR`, `pg.TextArray`, ...; `mysql.TINYINT`,
`mysql.Uint32`, `mysql.LONGBLOB`, ...; `sqlite.StrictInt`, `sqlite.StrictAny`,
...; `oracle.TimestampWithTimeZone`, `oracle.IntervalDayToSecond`,
`oracle.CLOB`, ... . Harvested type inventories live in
`catalog/types/<dialect>.json` for all five dialects: PostgreSQL 74, MySQL 41,
SQLite 6 (static STRICT types), Oracle 12c+ 26, Oracle 11g 24 (see
`catalog/SOURCES.md`).

| Logical | PostgreSQL | MySQL | SQLite | Oracle 12c+ | Oracle 11g |
|---|---|---|---|---|---|
| `Bool` | `BOOLEAN` | `BOOLEAN` | `INTEGER` | `NUMBER(1)` | `NUMBER(1)` |
| `SmallInt` | `SMALLINT` | `SMALLINT` | `INTEGER` | `NUMBER(5)` | `NUMBER(5)` |
| `Int32` | `INTEGER` | `INT` | `INTEGER` | `NUMBER(10)` | `NUMBER(10)` |
| `BigInt` | `BIGINT` | `BIGINT` | `INTEGER` | `NUMBER(19)` | `NUMBER(19)` |
| `Float64` | `DOUBLE PRECISION` | `DOUBLE` | `REAL` | `BINARY_DOUBLE` | `BINARY_DOUBLE` |
| `Decimal(p,s)` | `NUMERIC(p,s)` | `DECIMAL(p,s)` | `NUMERIC(p,s)` | `NUMBER(p,s)` | `NUMBER(p,s)` |
| `Text` | `TEXT` | `LONGTEXT` | `TEXT` | `CLOB` | `CLOB` |
| `Char(n)` | `CHAR(n)` | `CHAR(n)` | `TEXT` | `CHAR(n)` | `CHAR(n)` |
| `VarChar(n)` | `VARCHAR(n)` | `VARCHAR(n)` | `TEXT` | `VARCHAR2(n)` | `VARCHAR2(n)` |
| `Bytes` | `BYTEA` | `BLOB` | `BLOB` | `BLOB` | `BLOB` |
| `Date` | `DATE` | `DATE` | `TEXT` | `DATE` | `DATE` |
| `Timestamp` | `TIMESTAMP` | `DATETIME(6)` | `TEXT` | `TIMESTAMP` | `TIMESTAMP` |
| `TimestampTZ` | `TIMESTAMPTZ` | `TIMESTAMP` | `TEXT` | `TIMESTAMP WITH TIME ZONE` | `TIMESTAMP WITH TIME ZONE` |
| `UUID` | `UUID` | `CHAR(36)` | `TEXT` | `RAW(16)` | `RAW(16)` |
| `JSON` | `JSONB` | `JSON` | `TEXT` | `CLOB` | `CLOB` |
| `Time` | `TIME` | `TIME` | `TEXT` | ❌ | ❌ |
| `TimeTZ` | `TIMETZ` | ❌ | `TEXT` | ❌ | ❌ |
| `Bit(n)` | `BIT(n)` | `BIT(n)` | ❌ | ❌ | ❌ |
| `IntervalType` | `INTERVAL` | ❌ | ❌ | `INTERVAL DAY TO SECOND` | `INTERVAL DAY TO SECOND` |

- Invalid params (`VarChar(0)`, `Decimal(5,6)`, unset `Type{}`, bad `NativeType`) fail at `ToSQL`.
- `Column[T]`/`Field[T]` still carries only the Go/scan type; SQL types live here, in `CastType`,
  and in the (future) generated schema metadata.

Basic `CREATE TABLE` (`create.go`):

```go
db.CreateTable("users").
    IfNotExists().
    Column("id", squill.BigInt).PrimaryKey().Identity().
    Column("email", squill.VarChar(255)).NotNull().Unique().
    Column("active", squill.Bool).NotNull().Default(true).
    Column("created_at", squill.TimestampTZ).NotNull().DefaultExpr(squill.Raw("CURRENT_TIMESTAMP"))
```

- `Identity()` renders `GENERATED BY DEFAULT AS IDENTITY` (PG, Oracle 12c+),
  `AUTO_INCREMENT` (MySQL), `INTEGER PRIMARY KEY AUTOINCREMENT` (SQLite, requires
  `PrimaryKey()` + integer type, rejects `Default`); Oracle 11g → `UnsupportedError`
  (`FeatureIdentity`). Identity + `Default` is rejected everywhere.
- `IfNotExists` → `FeatureCreateIfNotExists` (PG/MySQL/SQLite; Oracle unsupported).
- `Default` renders bool via `FeatureBoolLiteral` (PG/MySQL/SQLite `TRUE/FALSE`, Oracle
  `1/0`), numeric literals (rejecting `NaN`/`±Inf`), and strings as dialect-safe
  literals: `'` doubled everywhere, `\` doubled as well on MySQL (backslash-escape
  mode), NUL bytes rejected; unsupported Go types fail. Keep string defaults
  constant-only. `DefaultExpr` renders any expression
  (`Raw("CURRENT_TIMESTAMP")`). DEFAULT is emitted before inline constraints
  (`DEFAULT 1 NOT NULL`) because Oracle rejects the reverse order.
- DDL expressions (`DefaultExpr`, table `Check`, partial index `Where`) are
  rendered through a DDL guard: any expression that would emit a bound
  parameter fails at ToSQL time (`DDL expression cannot contain bound
  parameters`), because DDL cannot bind values. Use constants or `Raw` with
  inline literals.
- Table-level constraints are added on `CreateTableBuilder` (`PrimaryKey`,
  `Unique`, `ForeignKey(...).OnDelete/OnUpdate`, `Check`). Chain `.Table()`
  after a column to reach them:
  `CreateTable("orders").Column("id", BigInt).Column("user_id", BigInt).Table().PrimaryKey("id", "user_id").ForeignKey([]string{"user_id"}, users, "id").OnDelete("CASCADE")`.
  Referential actions are whitelisted (`CASCADE`, `RESTRICT`, `SET NULL`,
  `SET DEFAULT`, `NO ACTION`); dialect limits fail with `*UnsupportedError`:
  MySQL requires explicit referenced columns (`FeatureForeignKeyImplicitTarget`),
  Oracle has no `ON UPDATE` (`FeatureForeignKeyOnUpdate`) and only
  `ON DELETE CASCADE` / `SET NULL` (`FeatureForeignKeyDeleteExtended`).
- Generated columns accept any constant expression (the DDL bind check
  rejects parameters); `STORED` on PG/MySQL/SQLite, `VIRTUAL` on Oracle, and
  `GeneratedAs` cannot combine with `Default`/`Identity`. `CreateTableAs` and
  `Temporary` cover CTAS/temp tables.
- Named constraints inside `CREATE TABLE` remain out of scope; use
  `AlterTable(...).AddUnique/AddCheck/AddForeignKey` after the fact or the
  `Table()` constraint helpers.
- DDL table arguments accept a single dotted `schema.table` path and quote each
  part (`CREATE TABLE "public"."users"`, `DROP TABLE`, `TRUNCATE`, `ALTER TABLE`,
  `CREATE INDEX ... ON schema.table`). `DROP INDEX` names accept `schema.index`
  on PG/SQLite/Oracle. Index names in `CREATE INDEX` are always quoted as one
  identifier. More than one dot is treated as a single identifier.

## 5. Functions, aggregates and window functions

**Layers (don't mix them):** (1) query structure = builders/clauses (`Select/Where/Join/GroupBy...`), not functions. (2) typed expression helpers (`Coalesce`, `Lower`, aggregates, window funcs) = Expr/Value nodes with dialect-aware rendering. (3) `Func[T]` = global plain function-call Expr (no matrix/support check). (4) `SemanticFunc[T]` = Function-id Expr resolved by dialect function cell. (5) dialect-package owned helper (`pg.X`/`oracle.X`) = dialect-specific Expr guarded by `Owned(...)`. (6) `Raw` = trusted raw SQL fragment for special syntax.

| Kind | API | Status | Notes |
|---|---|---|---|
| Generic function | `Func[T](name, args...)` | ✅ | name validated (identifier / dotted path); non-Expr args bound; strings are values |
| Keyword / niladic value | `Keyword[T](name)` | ✅ | bare SQL keyword without parentheses, e.g. `CURRENT_TIMESTAMP`, `SYSTIMESTAMP` |
| Cast | `Cast[T](x, type)` | ✅ | see §4 |
| Scalar wrappers | `Lower`, `Upper`, `Length`, `Substr`, `Coalesce`, `NullIf`, `Round`, `Abs` | ✅ | resolved through the function matrix (see §6); non-Expr args bound |
| Semantic functions | `Least[T](vals ...Value[T])`, `DateTrunc(unit DateUnit, v Value[time.Time])` with `DateYear`, `DateQuarter`, `DateMonth`, `DateWeek`, `DateDay`, `DateHour`, `DateMinute`, `DateSecond` | ✅ | `Least` ignores NULL and requires at least two values (PG native; MySQL/Oracle `LEAST` and SQLite scalar `MIN` propagate NULL, so those cells are `SupportNone` + gap); `DateTrunc` uses PostgreSQL `date_trunc` semantics (ISO weeks, same unit names) and is PG native; Oracle `TRUNC(datetime, fmt)` returns DATE with format models and is not conformance-verified, MySQL/SQLite have no equivalent, so those cells are `SupportNone` + gap. Unknown `DateUnit` and arity errors fail closed at `ToSQL` |
| Dialect-only functions | `pg.ToChar`, `pg.JSONBArrayElementsText`, `pg.Concat`, `pg.GenRandomUUID`, `oracle.ToChar` | ✅ | owned by their dialect package (`*DialectMismatchError` on another factory); no core helper. `pg.ToChar(v, format)` binds the format; `oracle.ToChar(v, format)` inlines the format through the `ValidDateFormat` allowlist; `pg.Concat` ignores NULLs and requires at least one value; `pg.GenRandomUUID` renders `CAST(gen_random_uuid() AS text)`; `pg.JSONBArrayElementsText` is set-returning. Matrix rows `to_char`, `jsonb_array_elements_text`, `concat`, `gen_random_uuid` are native only to their owner dialect(s) with gap entries elsewhere |
| Per-dialect "now" | `pg.Now()`, `mysql.Now()`, `sqlite.Now()`, `oracle.Now()` | ✅ | `now()`, `NOW()`, `CURRENT_TIMESTAMP`, `SYSTIMESTAMP` |
| PostgreSQL anchors | `pg.ClockTimestamp()`, `pg.StatementTimestamp()`, `pg.LocalTimestamp()` | ✅ | `clock_timestamp()`, `statement_timestamp()`, `LOCALTIMESTAMP`; `now()` is the *transaction* start |
| Oracle date parsing | `oracle.ToDate(v, format)`, `ValidDateFormat(format)` | ✅ | `TO_DATE(:1, 'YYYY-MM-DD')`: value bound, model inlined through an allowlist; unsafe model fails closed |
| SQLite time window | `sqlite.Ago(n, unit)` | ✅ | `datetime('now', '-35 minutes')`; unknown unit fails closed (SQLite ignores unknown modifiers silently) |
| Upsert split | `pg.WasInserted()` | ✅ | `(xmax = 0)` for `RETURNING` |
| Bound array equality | `pg.AnyOf(col, vals)` | ✅ PG | `("col" = ANY($1))` - one array bind, unlike `In`; driver must encode the slice (pgx yes, `lib/pq` via `pq.Array`) |
| Fail-closed helper | `Err(err)` | ✅ | expression whose render fails with a fixed error |
| Aggregates | `Count`, `CountStar`, `CountDistinct`, `Sum[T]`, `Avg[T]`, `Min[T]`, `Max[T]` | ✅ | return `*Agg[T]` (embeds `Value[T]`): predicates + chained modifiers work on the result |
| Aggregate modifiers | `Agg.Distinct()`, `Agg.OrderBy(...)`, `Agg.Filter(cond)`, `Agg.WithinGroup(...)` | ✅ | `Filter`: native PG/SQLite, `CASE WHEN` emulation MySQL/Oracle. `OrderBy`: native PG/SQLite (3.44+), else `*UnsupportedError`. `WithinGroup`: native PG/Oracle, else `*UnsupportedError` |
| Ordered-set aggregates | `PercentileCont(frac, expr)`, `PercentileDisc(frac, expr)` | ✅ | `PERCENTILE_*(?) WITHIN GROUP (ORDER BY expr)`; fraction bound; PG/Oracle native |
| String aggregate | `StringAgg(v, sep).OrderBy(...)` | ✅ | PG `STRING_AGG(expr, $n [ORDER BY ...])`; SQLite `GROUP_CONCAT(expr, ? [ORDER BY ...])`; MySQL `GROUP_CONCAT(expr [ORDER BY ...] SEPARATOR 'sep')`; Oracle `LISTAGG(expr, 'sep') WITHIN GROUP (ORDER BY ... / NULL)`. Separator bound on PG/SQLite, inline escaped literal on MySQL/Oracle |
| Window functions | `RowNumber`, `Rank`, `DenseRank`, `Ntile`, `Lead`, `Lag`, `FirstValue`, `LastValue`, `CumeDist`, `PercentRank`, `NthValue(v, n)`, `WindowFunc[T](name, args...)` → `.Over(...)` | ✅ | `Lead(v [, offset])`; use `WindowFunc("LEAD", v, offset, default)` for a default-value arg; `Over(...)` is required; `NthValue`'s `n` is inlined |
| Window spec | `Over(PartitionBy(...), OrderBy(...), RowsBetween/RangeBetween/GroupsBetween(...))` | ✅ | bounds: `UnboundedPreceding()`, `Preceding(n)`, `CurrentRow()`, `Following(n)`, `UnboundedFollowing()`, and interval bounds for RANGE (below) |
| Named windows | `Window(name, opts...)` + `SelectBuilder.Window(...)`, `.OverNamed(name)` on `WinFn`/`Agg` | ✅ PG/MySQL/SQLite/Oracle 12c+ | renders `WINDOW "w" AS (...) ... OVER "w"` after HAVING, before ORDER BY; Oracle 11g returns `*UnsupportedError` (`FeatureNamedWindow`) |
| Window frame `EXCLUDE` | `ExcludeCurrentRow()`, `ExcludeGroup()`, `ExcludeTies()`, `ExcludeNoOthers()` | ✅ PG/SQLite only | requires a frame (`RowsBetween`/`RangeBetween`/`GroupsBetween`); Oracle 21c+ supports it but squill keeps Oracle fail-closed (`FeatureWindowFrameExclude`) |
| `IGNORE`/`RESPECT NULLS` | `.IgnoreNulls()`, `.RespectNulls()` on `WinFn` | ✅ Oracle only | renders inside the call: `FIRST_VALUE(x IGNORE NULLS) OVER (...)`; other dialects `*UnsupportedError` (`FeatureIgnoreNulls`) |
| RANGE interval bounds | `PrecedingInterval(n, unit)`, `FollowingInterval(n, unit)` with `IntervalDay`, `IntervalHour`, ... | ✅ PG/MySQL/Oracle | `INTERVAL '1' DAY` (PG/Oracle) vs `INTERVAL 1 DAY` (MySQL); RANGE frames only; SQLite `*UnsupportedError` (`FeatureWindowRangeInterval`) |
| Curated aggregates | `ArrayAgg`, `JSONAgg`, `BoolAnd`, `BoolOr`, `Grouping(exprs...)` | ✅ (see notes) | `ARRAY_AGG` PG only; `JSONAgg` → `JSON_AGG`/`JSON_ARRAYAGG`/`json_group_array` (PG/MySQL/Oracle 12.2+/SQLite; Oracle 11g unsupported); `BOOL_AND`/`BOOL_OR` PG only; `GROUPING()` PG/MySQL/Oracle |
| Aggregate as window | `Sum(x).Over(...)`, `CountStar().Filter(cond).Over(...)` | ✅ | syntax order: `agg(...) [WITHIN GROUP (...)] [FILTER (WHERE ...)] [OVER (...)]` |
| GROUPS window frame | `GroupsBetween(...)` | ✅ PG/SQLite only | MySQL/Oracle/Oracle 11g return `*UnsupportedError` (`FeatureWindowFrameGroups`) |

Files: `value.go` (`Value[T]`, predicates, arithmetic, `Val`, `RawValue`),
`funcs.go` (`Func`, `Keyword`, `Cast`, scalar wrappers, aggregates + modifiers),
`func_matrix.go` (function matrix: `Function`, `FunctionCell`, `FunctionSupport`,
`FunctionMatrix`, `SemanticFunc`, `funcCall`),
`window.go` (window spec, frames, window functions), `join.go` (join kinds and
builders), `case.go` (`Case[T]`),
plus `pg|mysql|sqlite|oracle/funcs.go` for dialect "now" wrappers.
`catalog/constructs.json` tracks implemented vs planned entries.

## 6. Dialect capabilities — single source of truth

- Code: `features.go` → `featureSupport` (dialect × feature → `native` / `emulated` / `unsupported`).
- Programmatic: `squill.SupportMatrix()`, `squill.SupportMatrixMarkdown()`, `d.Support(f)`, `d.Supports(f)`, and `db.Supports(f)` on a factory.
- Human docs: [`docs/dialect-support.md`](dialect-support.md) (generated, test-enforced sync);
  the Pages landing page and catalog page (auto-generated by `cmd/site` from
  `SupportMatrix()` + `catalog/`); `docs/adding-a-dialect.md`.
- Adding a query difference: add a `Feature`, fill every dialect cell, branch in
  the node, extend `TestSupportLevelsMatchBehavior`, regenerate
  `docs/dialect-support.md`.

### Function matrix

- Code: `func_matrix.go` / `func_semantic.go` -> `funcSupport` (dialect x function -> native/emulated/unsupported), `Function`, `AllFunctions`, `FunctionCell`, `UnsupportedFunctionError`, `DateUnit`, `Least`, `DateTrunc`, `SemanticFunc`.
- Programmatic: `squill.FunctionSupport(d, fn)`, `squill.FunctionMatrix()`, `squill.FunctionMatrixMarkdown()`, `squill.SemanticFunc[T](fn, args...)`; custom dialects opt in with `NewDialect(...).Functions(...)` and derived dialects with `DeriveDialect(base).Functions(...)` (data only: `SupportNative` + valid `Name`, or `SupportNone` with `Reason`/`Alternate`; `SupportEmulated` is built-in only; `DateTrunc` requires dialect grammar and rejects `SupportNative` in custom cells). `.Functions` accepts user-defined `Function` ids alongside core ids; they stay out of `AllFunctions`/`FunctionMatrix()` and resolve only on the instance that declares them.
- Derived dialects copy base quoting/placeholder/pagination/features/types/pagination and built-in cells without mutating the base; resolution checks the derived `Functions` map first, then inherited base cells, then the fallback. Derived instances are independent, and chaining from an already-derived dialect is rejected.
- Fallback for dialects without a cell: portable standard-name helpers keep their standard spelling; semantic functions (`least`, `date_trunc`) and unknown user ids fail closed with `*UnsupportedFunctionError`. `Func[T]` stays the escape hatch outside the matrix.
- `SemanticFunc[T](fn, args...)` renders an id through the same `funcCall` path as `Least`/`DateTrunc`; `Expr` arguments render as expressions and other values stay bound. A typed user helper such as `Greatest[T]` can wrap it without a core release; missing cells fail closed with no partial SQL.

### Decision flows

#### Function / expression choice

```mermaid
flowchart TD
    A[Need SQL function/expression?] --> B{Core typed helper exists?<br/>Coalesce Lower Count Filter StringAgg ...}
    B -- Yes --> C[Use typed helper<br/>typed + dialect-aware<br/>native/emulated/unsupported]
    B -- No --> D{Plain call name args?}
    D -- No, special syntax --> E[Raw / expression composition<br/>json->>k ::cast arr 1 substring from]
    D -- Yes --> F{Need dialect matrix / per-dialect cell?}
    F -- No --> G[Func T name args<br/>global escape hatch<br/>emits name args<br/>no support check]
    F -- Yes --> H[SemanticFunc T FunctionID args<br/>resolved by function cell]
    H --> I{Cell exists & supported?}
    I -- Yes --> J[Render native/emulated cell]
    I -- No --> K[UnsupportedFunctionError / fail closed]
```

#### Feature support

```mermaid
flowchart TD
    A[Feature used in node] --> B{Dialect feature cell}
    B -- SupportNative --> C[Emit native SQL]
    B -- SupportEmulated --> D{Core has deterministic emulation?}
    D -- Yes --> E[Emit rewritten SQL]
    D -- No --> F[Bug: do not mark emulated without implementation]
    B -- SupportNone --> G[Fail closed<br/>*UnsupportedError]
```

#### New dialect

```mermaid
flowchart TD
    A[Add dialect] --> B[Declare every Feature in AllFeatures]
    B --> C{For each feature}
    C --> D[Native: truly supported]
    C --> E[Emulated: only if core emulation exists]
    C --> F[None: unsupported/unknown = safe default]
    A --> G[Set quote/placeholder/paginate/hooks]
    A --> H{Need SemanticFunc ids?}
    H -- No --> I[No function cells needed<br/>Func T still works]
    H -- Yes --> J[Provide .Functions cells]
    J --> K[Missing/None cell => unsupported]
```
- Dialect-only rows (`to_char`, `jsonb_array_elements_text`, `concat`, `gen_random_uuid`) record the owner package's helper in the matrix: native only for the owner dialect(s) (PG for all, Oracle too for `to_char`), gap entries elsewhere; there is no core callable helper and custom `SupportNative` is rejected.
- Aggregate rows (`count`, `sum`, `avg`, `min`, `max`) are listed for introspection; `Agg` keeps its own rendering and feature cells.
- Table below is generated; sync test: `TestFunctionMatrixDocsInSync`.

<!-- function-matrix:start -->
| Function | postgresql | mysql | sqlite | oracle (12c+) | oracle (11g) |
|---|---|---|---|---|---|
| coalesce | native | native | native | native | native |
| nullif | native | native | native | native | native |
| lower | native | native | native | native | native |
| upper | native | native | native | native | native |
| length | native | native | native | native | native |
| substr | native | native | native | native | native |
| round | native | native | native | native | native |
| abs | native | native | native | native | native |
| least | native | unsupported | unsupported | unsupported | unsupported |
| date_trunc | native | unsupported | unsupported | unsupported | unsupported |
| count | native | native | native | native | native |
| sum | native | native | native | native | native |
| avg | native | native | native | native | native |
| min | native | native | native | native | native |
| max | native | native | native | native | native |
| to_char | native | unsupported | unsupported | native | native |
| jsonb_array_elements_text | native | unsupported | unsupported | unsupported | unsupported |
| concat | native | unsupported | unsupported | unsupported | unsupported |
| gen_random_uuid | native | unsupported | unsupported | unsupported | unsupported |
<!-- function-matrix:end -->

## 7. Exec layer (`squill/exec`)

| API | Status | Notes |
|---|---|---|
| `exec.Exec(ctx, r, stmt)`, `exec.Query`, `exec.QueryRow` | ✅ | `r` = `*sql.DB` / `*sql.Conn` / `*sql.Tx` via `Runner` / `RowQuerier` |
| `exec.WithTx(ctx, db, fn)`, `exec.WithTxOptions(ctx, db, opts, fn)` | ✅ | commit on nil; rollback on error/panic; panic re-raised |
| `Tx.Exec/Query/QueryRow(ctx, stmt)` | ✅ | same as package funcs on the transaction |
| `Tx.Savepoint(ctx, name)`, `Tx.RollbackTo(ctx, name)` | ✅ | name validated as identifier |
| `exec.All[T]`, `exec.Fetch`, `exec.QueryRowScan` | ✅ | scan-callback collector, per-row callback, single-row scan; work with `*sql.DB`/`*sql.Conn`/`*sql.Tx` |
| `exec.StructScan[T]`, `exec.StructAll[T]`, `exec.StructOne[T]` | ✅ | struct scanning by `db:"col"` tag or case-insensitive field name; flattened embedded structs (incl. `*Struct`), `db:"-"` skip, pointer/`sql.Scanner` fields for NULLs; unknown column is an error; `StructOne` returns `sql.ErrNoRows` when empty. The column→field mapping is cached per struct type and result-set shape; `StructAll` binds destinations once per result set and reuses them across rows |
| `exec.Prepare(ctx, p, stmt)` → `*exec.Stmt` | ✅ | renders + prepares once (`SQL()`, `Exec`, `Query`, `QueryRow`, `Close`); reuses the same SQL and args, safe for concurrent use; rendering error returned before touching the DB |
| `exec.StmtAll[T]`, `exec.StmtFetch`, `exec.StmtQueryRowScan` | ✅ | row helpers on a prepared `*Stmt` (e.g. `StmtAll(ctx, st, exec.StructScan[User])`) |
| `exec.StmtCache` (`NewStmtCache(src)`, `NewStmtCacheLimit(src, max)`) | ✅ | optional `Runner`+`RowQuerier` over `*sql.DB`/`*sql.Conn`/`*sql.Tx`: prepares each distinct SQL once, reuses `*sql.Stmt`, `Close()` releases them; `ExecContext`/`QueryContext` return `ErrStmtCacheClosed` after close; `QueryRowContext` delegates to the source on prepare error so Scan reports it (safe concurrently on `*sql.DB`). Prepares run outside the cache lock, so distinct SQL never queues behind a slow prepare; same-SQL waiters honour their context. Unbounded by default; `NewStmtCacheLimit` evicts earliest-inserted statements and re-prepares on demand; `Len()` reports cached statements. Failed prepares are not cached |
| `exec.ExecBatch`, `Tx.ExecBatch` | ✅ | sequential batch; stops at first render/exec error (error names statement index); wrap in `WithTx` for atomicity; prefer one multi-row `Insert`/`Values` for bulk writes |

Cached prepared statements - pass the cache where a `Runner`/`RowQuerier` is
expected; each distinct rendered SQL text is prepared once:

```go
cache := exec.NewStmtCache(db)
defer cache.Close()

stmt := pg.Select(id).From(users).Where(id.Eq(int64(7)))
for i := 0; i < 3; i++ {
    if _, err := exec.Exec(ctx, cache, stmt); err != nil { // prepared once, reused after
        return err
    }
}
```

The cache is a thin wrapper: it never rewrites SQL, so a `StmtCache` over a
`*sql.Tx` keeps the transaction's statement lifetime, and `Close()` releases
every statement it prepared.

Paginated SQL renders a distinct text per limit/offset, which would grow an
unbounded cache forever. Use `NewStmtCacheLimit(db, n)` when callers can
generate unbounded statement shapes; it evicts the earliest-inserted statement
and re-prepares on demand.

## 8. Codegen (`squill/gen`)

Optional, dependency-free code generation (spec: [`codegen.md`](codegen.md)).
The generator never imports a database driver; live introspection needs the
caller to link one.

| API | Status | Notes |
|---|---|---|
| `gen.Schema`, `gen.Namespace`, `gen.Table`, `gen.Column`, `gen.ForeignKey` | ✅ | dialect-neutral model shared by every source |
| `gen.ParseSchemaJSON` (`squill-schema/1`) | ✅ | unknown keys, missing `nullable`, bad format, trailing data, duplicate tables/columns, NUL names are errors |
| `gen.ParseDDL` | ✅ | positioned parser for the documented subset in all five dialects; `primary key`/identity imply NOT NULL; MySQL needs `USE db;` or `db.table`, Oracle needs `SCHEMA.TABLE`; everything else fails closed |
| `gen.HarvestSQL`, `gen.ParseHarvest` (`squill-harvest/1`) | ✅ | print-only introspection SQL and TSV stream parsing: PostgreSQL, MySQL, SQLite, Oracle 12c/11g |
| `gen.ParseSchemaDocument` | ✅ | `-json` auto-detection: `{` = JSON document, else harvest TSV |
| `gen.MergeSchemas` | ✅ | apply several `-ddl` files in order; duplicate tables rejected |
| `gen.ParseTypeMap`, `gen.LoadTypeMap`, `gen.TypeMap` | ✅ | `catalog/codegen/<dialect>.json` SQL -> Go mapping; import allowlist; unknown types become `[]byte` aliases |
| `gen.Config`, `gen.Generate` | ✅ | deterministic, `go/format`ed `schema.go` + optional `rows.go`; pointer or `sql.Null[T]` nullability; frozen since `0.3.4` |
| `gen.Introspect`, `gen.Run`, `gen.ValidateDSN` | ✅ | live introspection through `database/sql`; `env:NAME`/`file:PATH` only (first line, 64 KiB cap); read-only session (Oracle: explicit transaction); row/byte caps; one connection; driver linked by the caller |
| `gen.HarvestFormat`, `gen.SchemaJSONFormat`, `gen.DefaultTimeout`, `gen.NullStyle*`, `gen.DefaultAlias`/`gen.DefaultBytes`, `gen.Filter` | ✅ | constants and filters used by the CLI |
| `gen.WriteFiles`, `gen.GeneratedHeader` | ✅ | atomic, ownership-checked output writing (refuses to overwrite non-generated files; removes stale generated `rows.go`) |

CLI: `cmd/squill-gen` (`-json`, `-ddl`, `-dsn`, `harvest`, `-rows`,
`-row-suffix`, `-null-style`, `-strict`, `-schema`, `-table`, `-exclude`,
`-types`, `-timeout`). Validation harness: `scripts/livecheck.ps1` (L3 driver
parity, throwaway module) and `.github/workflows/codegen-live.yml` (L2, real
PostgreSQL).

Corpus tooling: `cmd/sqlcorpus` (package `internal/sqlcorpus`, internal and
never shipped) harvests the PostgreSQL, SQLite and MySQL regression suites into
a **gitignored** local corpus plus two reports:

- `gap-report.md` - the catalog constructs the engines actually exercise, with
  the `planned` ones ranked by frequency (the evidence-ranked backlog);
- `reference.md` - one engine-tested statement per construct, per dialect, to
  implement a node against.

`go run ./cmd/sqlcorpus` fetches and caches upstream (or reads a local clone
with `-src`), dedupes by statement shape and writes to
`testdata/sql/reference/`. Nothing it produces is committed: the MySQL suite is
GPL, and the corpus is regenerable. See [`docs/sql-corpus.md`](sql-corpus.md).

## 9. Where to update what

| Change | Files to touch |
|---|---|
| New feature / emulation | `features.go`, node file, `features_internal_test.go` (`dialectID` list), `features_test.go`, `rawsql_test.go` if placeholder changed, `docs/dialect-support.md` (regen), `docs/reference.md`; Pages matrix auto-updates from `features.go` |
| New dialect | `features.go` (id, matrix row, `BuiltinDialects`), `dialect.go` (or `dialect_<name>.go`), `<name>/<name>.go`, tests (`factories()`, pagination, features, raw), `docs/dialect-support.md` (regen), `docs/reference.md`, `docs/adding-a-dialect.md`; Pages matrix/columns auto-update |
| New statement / clause / expression | new root file, `DB` factory, `Statement` assertion, tests, `docs/reference.md`; flip the matching entry in `catalog/constructs.json` to `implemented` (Pages catalog/pills/backlog auto-update on push) |
| New exec API | `exec/*.go`, `exec/exec_test.go`, `docs/reference.md` §7, README exec section |
| New doc/template | `AGENTS.md` links if appropriate |
| Security-relevant API | `docs/security.md` + tests (quoting, placeholder mismatch, whitelist guidance) |
| Coverage/test layers | `docs/reference.md` §10; Pages coverage cards are generated from `coverage.out` on every deploy |
| Pages layout/content | `internal/site/templates/*.html` + `internal/site` data builders (`cmd/site` is only a thin CLI wrapper; never commit generated `_site` HTML) |

## 10. Security

See [`docs/security.md`](security.md): value vs identifier vs syntax positions,
whitelisting dynamic choices, `Raw`/`RawSQL` rules, LIKE escaping, emulation
caveats, logging/PII, review checklist.

## 11. Test & coverage map

Measure: `go test ./... -coverprofile=coverage.out` then `go tool cover -func=coverage.out`.
Remember: this is **statement coverage of implemented code**, not "all possible
queries". Combinatorial assurance comes from the matrices layered on top.

Live artifacts are built into `_site/` by the Pages workflow
(`.github/workflows/pages.yml`) on every push to `main`:

- `index.html` — coverage cards parsed from `coverage.out`, surface progress from
  `catalog/constructs.json`, dialect matrix from `features.go`
- `catalog.html` — full construct + function-inventory dashboard
- `examples.html` — every runnable godoc example, extracted from the
  repository's `*_test.go` files (function source + the asserted
  `// Output:` block); parsing only, examples are never executed by `cmd/site`.
  The scanned packages are `exampleSources` in `internal/site/examples.go`
  (`squill`, `pg`, `mysql`, `sqlite`, `oracle`, `exec`, `codegen`)
- `coverage.html` / `coverage.txt` — `go tool cover -html` / `-func` output of
  the same `coverage.out`

Nothing generated is committed (`_site/` is gitignored). Local preview:
`go test ./... -count=1 -coverprofile=coverage.out` then
`go run ./cmd/site -out _site -coverage coverage.out`.

| Layer | What it proves | Where |
|---|---|---|
| Unit / golden SQL per dialect | expected SQL + args for each node | `squill_test.go`, `rawsql_test.go`, `agg_window_test.go`, `types_test.go`, `create_test.go`, `upsert_test.go`, `statement_extra_test.go`, `remaining_test.go`, `schema_test.go`, `enhancements_test.go`, `nested_test.go`, `types_extra_test.go`, `dialect_dsl_test.go`, `clone_test.go`, `locking_test.go`, `operators_test.go`, `ddl_extra_test.go`, `ddl28_test.go` |
| Security regression / escaping | literal escaping, quote-embedded identifiers, fallback dialect path, `Raw` mismatch | `security_test.go` |
| Render benchmarks | `ToSQL` ns/op + allocs/op per dialect/hot path (`go test -bench . -benchmem`) | `bench_test.go` |
| Feature matrix completeness | every dialect × every `Feature` declared | `features_internal_test.go` |
| Feature behavior | rendered output matches `native`/`emulated`/`unsupported` for all 5 dialects × every `Feature` | `features_test.go` |
| Dialect pagination matrix | limit / offset / both across 5 dialects (and Oracle 11g ROWNUM wrap) | `TestPaginationPerDialect` |
| Support-matrix sync | generated matrix in `docs/dialect-support.md` matches `featureSupport` | `TestREADMESupportMatrixInSync` |
| Exec / tx | exact driver call log: BEGIN/COMMIT/ROLLBACK, panic rollback, savepoints, injection-name rejection | `exec/exec_test.go` (fake `database/sql/driver`, zero deps) |
| Exec helpers | scanning (callbacks + structs), prepared-statement reuse, batch/fetch failure paths | `exec/fetch_test.go`, `exec/prepare_scan_test.go`, `exec/stmt_cache_test.go` |
| Engine regression corpus (local) | extractor/normalizer/dedup/classifier against fixtures; live corpus is generated, never committed | `internal/sqlcorpus/*_test.go`, `cmd/sqlcorpus/main_test.go` |
| Real-engine conformance | rows and semantics, not SQL text: generated scripts run by `psql`/`mysql`/`sqlite3` and diffed against committed `ok:<case>` markers (`go run ./cmd/conformance -out _conformance`) | `internal/conformance/*_test.go`, `testdata/conformance/*.expected`, `.github/workflows/conformance.yml` |
| Parameter budgets | fail-closed limits per dialect, `InChunked` ordering/ceiling, `Chunked` split/refusal | `budget_test.go` |
| Zero-value builders | every DB-backed `ToSQL` returns the missing-dialect error (no panic); `DB.Supports` matches `Dialect().Supports` | `zero_value_test.go` |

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
