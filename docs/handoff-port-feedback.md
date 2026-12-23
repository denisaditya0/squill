# Handoff - port-feedback API additions (shipped in `v0.4.2`; 2.6-2.9 deferred to `0.4.3`)

Status: **shipped in `v0.4.2`** - 2.1-2.5, the 2.10/2.11 hardening and the
scoped-fields batch in [`handoff-scoped-fields.md`](handoff-scoped-fields.md)
landed in the release. Additive except the fail-closed hardening in 2.10/2.11;
no change to the `Statement` interface (`{ToSQL() (string, []any, error)}`).
**2.6** (typed output aliases, `Output[T]`), **2.7** (function matrix), **2.8**
(typed DML assignments) and **2.9** (checked column metadata / value ranges)
were **deferred to `0.4.3`**: 2.6, 2.8 and 2.9 have **landed on `main` for
`0.4.3`**, and 2.7 (function matrix) is the one item still open. New report
items go to `0.4.3` or later too. See the per-item notes for the shipped
decisions.

Source: the `apimicro-testing-hub` BAU analytics port
(`internal/integration/database/bau_analytics.go`, 12 queries on squill
`v0.3.11`, verified against PostgreSQL 15.13). Read [`AGENTS.md`](../AGENTS.md)
first; this document does not relax any rule there.

## 1. Evidence from the port

The 12 BAU analytics queries are raw-SQL-free except for `Raw` constants:

| Hub site | Current `Raw` | Why today | Candidate |
|---|---|---|---|
| `bauDurSec` | `Else(Raw("NULL"))` | no `NULL` value expression; `IsNull()` is only a predicate | `Null[T]()` / `ElseNull()` (2.2) |
| `BauOutcomeTrend` | `GroupBy(Raw("1"))`, `OrderBy(Raw("1 DESC"))` | no positional select reference; `GroupBy(1)` is an `invalidExpr` | `Ordinal(n)` / `Desc(Ordinal(n))` (2.1) |
| `BauServiceReliability` | `GroupBy(Raw("1"))` | same; first projection is `COALESCE(NULLIF(service,$1),$2) AS service` | `Ordinal(1)` (2.1) |
| `BauTypeBreakdown` | `GroupBy(Raw("1"))` | same; first projection is `COALESCE(NULLIF(LOWER(test_type),$1),$2) AS test_type` | `Ordinal(1)` (2.1) |
| `BauSlowestServices` | `GroupBy(Raw("1"))` | same as `BauServiceReliability` | `Ordinal(1)` (2.1) |
| `BauDurationTrend` | `GroupBy(Raw("1"))`, `OrderBy(Raw("1 DESC"))` | same as `BauOutcomeTrend` | `Ordinal(n)` (2.1) |

Parameter counts grew because every literal is bound, the optional filter binds
its value twice (`($n = '' OR col = $n)`), and a reused expression re-binds its
constants (the duration CASE binds `0`/`7200` once per occurrence):

| Query | raw SQL params | squill params |
|---|---|---|
| `BauAnalyticsTotals` | 3 | 20 |
| `BauOutcomeTrend` | 3 | 13 |
| `BauServiceReliability` | 4 | 18 |
| `BauFlakyScenarios` | 4 | 25 |
| `BauScenarioReliability` | 4 | 20 |
| `BauSlowestServices` | 4 | 24 |
| `BauScenarioRuns` | 5 | 15 |
| `BauBucketRuns` | 5 | 12 |

Two transport-side workarounds also point at core gaps:

- `QueryCtx` classifies reads with
  `strings.HasPrefix(strings.TrimSpace(strings.ToUpper(sql)), "SELECT")`. All
  12 queries start with `SELECT` today, but a squill `WITH ... SELECT` read
  would be routed to the admin-token write path (2.5).
- Outer drill-down queries re-declare aliases by hand as
  `NewUnqualifiedField[any]("last_seen")`, `NewUnqualifiedField[int64]("runs")`
  because `As(expr, alias)` returns only `Expr` (2.6).
- 17 calls across the files reviewed so far (`bau_analytics.go`, `user.go`,
  `activity_log.go`) still pass function names as strings to
  `squill.Func[T]("name", ...)`: `bau_analytics.go` has `coalesce` (1),
  `to_char` (6), `date_trunc` (3), `jsonb_array_elements_text` (2), `least` (1);
  `user.go` adds `concat` (2) and `ANY` (1); `activity_log.go` adds
  `gen_random_uuid` (1). `coalesce` and `ANY` already have v0.3.11 replacements
  (`Coalesce` with `.Value`, `squill.Any`); the rest wait on 2.7.

## 2. Scope (ordered)

### 2.1 `squill.Ordinal(n)` - positional select references - **landed on `main`**

```go
GroupBy(squill.Ordinal(1))              // GROUP BY 1
OrderBy(squill.Desc(squill.Ordinal(1))) // ORDER BY 1 DESC
```

- `Ordinal(n int) Expr` (plus `Asc`/`Desc` work through the existing `toExpr`
  path); `n < 1` fails closed at `ToSQL` and never emits SQL text.
- Not a raw sink: it renders the validated decimal integer, not a caller
  string.
- Dialect policy: `ORDER BY` ordinals are accepted by all five built-ins;
  `GROUP BY` ordinals need their own `features.go` cell - PostgreSQL, MySQL and
  SQLite native; **Oracle has no ordinal `GROUP BY`** (a numeric literal there is
  a constant expression, not a position), so the expected cell is `SupportNone`
  and `GroupBy(Ordinal(n))` returns `*UnsupportedError` on Oracle. Confirm on
  Oracle `slim` and on MySQL 8.4 (positions are accepted; a deprecation warning
  does not fail) before the cell lands, and never guess the cell.
- Design question for review: a builder-aware
  `SelectBuilder.GroupBySelect(n)` / `OrderBySelect(n, desc)` that re-emits the
  nth projection would also work where `GROUP BY` ordinals are unsupported and
  would not drift when the SELECT list is reordered. Caveat: re-emitting the
  expression re-binds its arguments (the `COALESCE(NULLIF(...))` group keys)
  until 2.4 lands, and a select item can be a bare alias `As(...)` whose
  inner expression must be recovered from the projection node. Minimum slice is
  `Ordinal`; treat `GroupBySelect` as optional scope.
- Tests: render for all five dialects, `n < 1`, `Desc`, `GROUP BY`/`ORDER BY`
  combination, feature matrix cell, real-engine conformance cases.
- Hub impact: removes 7 of the 8 `Raw` sites.

### 2.2 `squill.Null[T]()` - typed literal `NULL` - **landed on `main`**

```go
squill.NewCase[float64](nil).When(cond, secs).Else(squill.Null[float64]())
squill.NewCase[float64](nil).When(cond, secs).ElseNull() // convenience
```

- Renders the keyword `NULL` with no bound argument, typed as `Value[T]` so it
  composes with `Coalesce`, projections and predicates. The keyword is generic
  across the five dialects; no feature cell.
- Distinct from `Else(nil)` / `Val[any](nil)`, which bind a nil parameter
  (`$n`). Keep both and document the difference: the bound form is for values,
  the literal is for contexts where binds are rejected or a parameter is
  unwanted (hub: `bauDurSec` duration CASE).
- Tests: CASE with no matching row, `COALESCE`, projection, comparison; assert
  `ToSQL` args do not grow when `Null[T]()` is used.
- Hub impact: removes `Else(Raw("NULL"))` (the 8th `Raw`).

### 2.3 Optional-filter helpers - **landed on `main`**

The optional-filter idiom appears in `bau_analytics.go` (`env`, `type`) and in
other hub history queries:

```go
squill.OptionalEq(bauColTestEnv, env)
// numbered-bind dialects: ($n = '' OR "test_env" = $n)   - one bind
// ? dialects:             ($a = '' OR "test_env" = ?)    - two binds

squill.OptionalILikePrefix(bauColTestType, typ)
// shipped: ($n = '' OR "test_type" ILIKE $m ESCAPE '\')  - two binds, pattern
//          is EscapeLike(typ) + '%', so no concat operator is needed and
//          caller % / _ stay literal
```

- String-typed helpers first; a generic form needs an explicit sentinel, so do
  not guess zero values for arbitrary `T`.
- Reuse capability is detected inside `ctx` by whether the dialect numbers its
  placeholders (`Placeholder(1) != Placeholder(2)`), not by a dialect name.
  PostgreSQL/Oracle reuse the marker; MySQL/SQLite bind twice, which is what
  their SQL requires.
- Values stay bound in every branch; the empty sentinel is bound too. **NULL
  semantics:** the empty branch is a true constant, so a NULL column *is*
  included when the filter value is empty (that is what "all rows" means); with
  a real value the comparison is unknown, so NULL is excluded. The conformance
  suite pins both directions.
- The ILIKE prefix is deliberately **two binds** and escaped rather than
  `col ILIKE $n || '%'`: string concatenation is dialect-specific (`||` is OR in
  MySQL without `PIPES_AS_CONCAT`), which belongs to the `0.4.3` function
  matrix. The `ESCAPE '\'` clause follows the capability cell, so the
  `LOWER() LIKE LOWER()` emulation is byte-compatible with a literal prefix.
- Tests: both bind styles per dialect, shared numbering across subqueries,
  injection-shaped values stay bound, empty-vs-real NULL behaviour, plus
  real-engine conformance cases `optional_eq`, `optional_ilike_prefix` and
  `optional_null_semantics` on PostgreSQL 16, MySQL 8.4 and SQLite.
- Hub impact: replaces the hand-rolled `Or(Val(env).Eq(""), col.Eq(env))` shape;
  `OptionalEq` saves one bind per filter on numbered dialects. The ILIKE prefix
  stays two binds until a concat capability exists.

### 2.4 Bind reuse and shared `Param` - **landed on `main`** (`Param` only)

Two separate causes, one shipped tool:

- **`squill.Param[T](v T) Value[T]`** (landed) - a handle for a value used in
  several expressions: first use binds, later uses in the same statement re-emit
  the same `$n`/`:n` where the dialect numbers placeholders; `?` dialects bind
  again. State is a lazily allocated per-render map keyed by node identity, so
  ordinary renders pay nothing, nothing leaks across statements, and a shared
  `Param` is read-only (covered by a concurrent-render test).
- **Opt-in statement-level dedup** - **not implemented, deliberately**: merging
  equal `(Go type, value)` args changes rendered SQL and argument indexes
  silently. `Param` covers the intended reuse explicitly; revisit only with a
  concrete request and a builder-level switch.

Constraints:

- Only reuse a bind when the value is comparable and the Go type is identical;
  never merge nil with non-nil; never touch `Raw` args.
- First-occurrence placeholder numbering must stay continuous across
  subqueries, UNION/CTE branches and nested builders.
- Budget checks (`MaxParams`) count the final params, so reuse must happen
  before the fail-closed budget check.
- `ToSQL()` signature unchanged; no new dependencies.
- Tests: numbering across nested/UNION/CTE, budget interaction, `?` dialects
  render byte-identical to today, shared `Param` handle under `-race`,
  repeated-CASE hub shape.

Expected hub effect: `BauFlakyScenarios` 25 -> about 10 and
`BauAnalyticsTotals` 20 -> about 9 once 2.3 and 2.4 are both in (confirm with
the hub SQL matrix).

### 2.5 `StatementKindOf(stmt)` / read-only metadata - **landed on `main`**

```go
type StatementKind int // Select, Insert, Update, Delete, DDL, Unknown
func StatementKindOf(stmt Statement) StatementKind
```

- Additive without touching `Statement`: concrete builders (and `rawStatement`)
  implement an optional `statementKind() StatementKind` (same pattern as
  `paramBudget`), and a `KindOf` helper returns `Unknown` for custom/external
  statements so a caller treats them conservatively.
- `SelectBuilder`, `UnionBuilder`, `ValuesBuilder` -> `Select`; INSERT/UPDATE/
  DELETE builders -> write kinds; DDL builders -> `DDL`; `RawSQL` -> `Unknown`.
  A CTE carrying a data-modifying statement must report a write, not `Select`.
  A CTE body that cannot be classified (a `Raw`/unknown expression, or a nested
  CTE that is itself `Unknown`) makes the whole statement `Unknown`, never
  `Select`: conservative is the point.
- No SQL text parsing.
- Tests: every builder including zero-value instances, CTE select vs DML CTE,
  union/values, raw/custom.
- Hub impact: `utility.QueryStmt`/`QueryCtx` can classify read vs write from
  the statement instead of `HasPrefix("SELECT")`, removing the `WITH` trap
  before CTE migrations.

### 2.6 Typed output aliases - **in scope for `0.4.3`** - **landed on `main`**

Landed as `AsOutput[T](x, alias) Output[T]` (`output.go`):

- `Output[T]` embeds `Value[T]` as an **identifier reference** to the output
  column (the dialect-quoted alias), so predicates and ordering compose with it
  (`total.Gt(int64(10))`, `Desc(total)`, `EqExpr`, ...). It never expands to the
  aliased expression: `Select(total)` renders `"total"`.
- `Projection()` returns `x AS "alias"` (the same SQL as `As(x, alias)`) for the
  inner SELECT; `Alias()`/`Name()` return the alias. The alias is a code-level
  identifier (quoted, never user input); an empty alias fails closed at `ToSQL`
  and the zero value fails closed.
- Outer-query use on a single-source derived table replaces
  `NewUnqualifiedField[any]("last_seen")`, e.g.
  `d := SubqueryAs(inner, "d"); db.Select(d.Field[int64]("user_id")).From(d).Where(total.Gt(int64(10))).OrderBy(Desc(total))`.
  Like any unqualified reference, it becomes ambiguous with multiple sources;
  use `SubqueryAs(...).Field[T]` / `CTE.Field[T]` there. `SELECT` over the handle
  is also named for scoped-field validation.
- Documented caveats: `WHERE`/`HAVING` cannot rely on a select alias on servers
  that reject it (use `Projection()`'s underlying expression in the same
  SELECT); a plain identifier reference does not make `GROUP BY` resolve to the
  output alias.
- Constraint (unchanged and enforced by design): an output reference must remain
  an identifier reference and must not become a `GROUP BY` resolution rule.
  PostgreSQL resolves a bare name in `GROUP BY` to an input column first, so
  `COALESCE(NULLIF(service, ''), '(unknown)') AS "service"` grouped by
  `"service"` would group raw `''`/`NULL` values instead of the coalesced
  expression. Document this sharply if the node is added.
- Tests in `output_alias_test.go`: `Projection()` parity with `As` on all five
  dialects, same-SELECT `ORDER BY` through the reference, outer derived-table
  `WHERE`/`ORDER BY` (replacing `NewUnqualifiedField`), per-dialect quoting,
  identifier-only rendering and derived naming, empty alias / zero value
  fail-closed. The nested/subquery side (derived-table alias handles,
  projection-aware fields, ambiguity checks) lives in
  [`handoff-scoped-fields.md`](handoff-scoped-fields.md).

### 2.7 Function matrix + typed helpers (core semantic functions, per-dialect cells) - **in scope for `0.4.3`** - design settled; **slices 1-3 landed on `main`**

**0.4.3 design (settled):** the matrix turns function portability into data, like
`featureSupport`:

- `Function` (exported string id: `FunctionCoalesce`, `FunctionLeast`,
  `FunctionDateTrunc`, ...), `FunctionCell{Level SupportLevel; Name string;
  Reason, Alternate string}` (introspection result and custom-config unit), and
  `FunctionSupport(d, fn) FunctionCell`, `FunctionMatrix()`,
  `FunctionMatrixMarkdown()`.
- A core `funcCall{fn, args}` node resolves the render cell from the dialect:
  built-ins use the internal `funcSupport[d.id][fn]` table; `NewDialect`
  dialects use data cells from a new optional builder setter
  `.Functions(map[Function]FunctionCell)`; hand-written external `Dialect`
  implementations use the safe fallback. The `Dialect` interface is unchanged;
  there is no exported resolver hook - the custom path is the builder, so every
  cell is validated at `Build()`.
- Levels: `Native` (same documented semantics, dialect spelling), `Emulated`
  (core-owned deterministic rewrite, conformance-proven), `None`
  (`*UnsupportedFunctionError` naming dialect/function/reason/alternate, fail
  closed; no SQL emitted). Custom cells are data only: `Native{Name}` (valid SQL
  identifier) or `None`; `Emulated` is rejected at `Build()` until a core
  emulated cell exists (then it may select that emitter, additively).
- Fallback when a dialect has no cell/resolver: existing portable standard-name
  helpers (`Coalesce`, `NullIf`, `Lower`, `Upper`, `Length`, `Substr`, `Round`,
  `Abs`) keep rendering their standard spelling (no behavior change); semantic
  helpers (`Least`, `DateTrunc`) are `SupportNone`.
- Owned alternatives: dialect-only helpers stay in the dialect packages wrapped
  in `Owned(...)` (`*DialectMismatchError` on another factory). When a dialect
  has a similar function with different output/semantics/grammar, its core cell
  is `SupportNone` and the gap entry's `Alternate` names the owned helper -
  metadata only; the matrix never calls it.
- `0.4.3` cells: existing scalar helpers Native on all built-ins (same SQL);
  aggregate rows listed for introspection only (`Agg` rendering unchanged);
  `Least[T](vals ...Value[T])` ignore-NULL with >=2 args (PostgreSQL native;
  Oracle and MySQL `LEAST` return NULL when any argument is NULL, SQLite has no
  `LEAST` and scalar `MIN` propagates NULL, so those cells are `SupportNone` +
  gap entry); `DateTrunc(unit DateUnit, v Value[time.Time])` core with a
  code-constant `DateUnit` enum (`DateYear`/`DateQuarter`/`DateMonth`/`DateWeek`/
  `DateDay`/`DateHour`/`DateMinute`/`DateSecond`; PG native all units; Oracle
  `TRUNC(datetime, fmt)` returns DATE and uses format models, not
  conformance-verified, so Oracle is `SupportNone` for now; MySQL/SQLite
  `SupportNone`; custom dialects `SupportNone` because name-only cells cannot
  express the unit grammar, and custom `.Functions` reject `SupportNative` for
  `date_trunc`). Dialect-only
  additions: `pg.ToChar`, `oracle.ToChar`, `pg.JSONBArrayElementsText`,
  `pg.Concat`, `pg.GenRandomUUID` (owned; inventory 42 -> 47; also owner-only
  rows `to_char`, `jsonb_array_elements_text`, `concat`, `gen_random_uuid` in
  the matrix with gap entries elsewhere). `Func[T]` stays the escape hatch
  outside the matrix.
- Slices: (1) matrix core + existing helpers + `.Functions` + fallback +
  introspection/doc-sync tests (**landed**); (2) `Least`/`DateTrunc` + cells +
  conformance cases (**landed**); (3) dialect-only helpers + gap register +
  reference/docs updates (**landed**).

The two ported files still pass string names to `squill.Func[...]`, or work
around an existing helper, because the helpers cover only a subset of
functions:

| String name | Calls | Candidate tier | Notes |
|---|---|---|---|
| `coalesce` | 1 | Already in core: `squill.Coalesce` | `Agg[T]` embeds `Value[T]`, but Go embedding does not make `*Agg[T]` assignable to a `Value[T]` parameter: pass `.Value`. Line 130 became `squill.As(squill.Coalesce(squill.Sum(squill.Coalesce(bauOutRetry, 0)).Value, int64(0)), "total_retry")` (applied, matrix regenerated); no new API |
| `ANY` | 1 (`user.go` `anyEmail`) | Existing `squill.Any` works today | `squill.Any(userColEmail, "=", squill.Cast[string](squill.Val(pgArray(emails)), "text[]"))` renders `"email" = ANY (CAST($1 AS text[]))` (applied; verified on PostgreSQL 15.13). `pg.AnyOf` cannot express this path because it binds a Go slice while db-rest needs the PG array literal text - and go-sqlbuilder's text interpolator likewise rejects a non-byte slice with `ErrInterpolateUnsupportedArgs: only byte slices are supported` (worker `utils.Query` text path). Candidate: pre-encoded-array support (`pg.AnyOfArray` or `Value`-taking form) and clarify `Any`/`All`/`Some` docs - the error says "requires a subquery" but a parenthesized array expression renders and runs |
| `least` | 1 | Core semantic helper `squill.Least[T](vals ...Value[T])` + matrix cells | Not a name alias: PostgreSQL `LEAST` ignores NULLs, while MySQL and Oracle `LEAST` and SQLite scalar `min(a,b)` return NULL if any argument is NULL. A cell is only `SupportNative` where semantics match squill's defined semantics; otherwise deterministic emulation or `SupportNone` (fail closed) |
| `date_trunc` | 3 | Core semantic helper `squill.DateTrunc(unit, v)` **if** unit semantics can be pinned; otherwise PG-only helper | PG native; Oracle spells it `TRUNC(ts, fmt)` and week/ISO unit semantics differ; MySQL/SQLite have no equivalent. Map a unit only after real-engine conformance proves equality; otherwise the matrix marks it PG-only (core `squill.DateTrunc` with `SupportNone` cells) |
| `to_char` | 6 | Dialect-only helper (`pg.ToChar`, `oracle.ToChar`) | Format patterns are dialect grammar (`to_char` vs `DATE_FORMAT` / `strftime`); never translate a format string silently. A semantic time-format value is later (0.5.x retarget) work |
| `jsonb_array_elements_text` | 2 | Dialect-only helper (`pg.JSONBArrayElementsText`) | PG set-returning function; SQLite `json_each`, MySQL/Oracle `JSON_TABLE` have different shapes. Matrix marks it PG-only; a port report asks for a manual rewrite |
| `concat` | 2 (`user.go` `CountAdmins`, `CountActiveAdminsIn`) | Dialect-only helper `pg.Concat(...)` + gap entry with alternates | No v0.3.11 helper. Semantics differ: PG `concat` ignores NULLs, MySQL `CONCAT` returns NULL if any arg is NULL, Oracle `CONCAT` takes two args, SQLite `concat()` is 3.44+. Keep PG-only in the gap register unless squill defines an explicit NULL rule (`ConcatStrict` / `ConcatIgnoreNulls`) |
| `gen_random_uuid` | 1 (`activity_log.go` `InsertActivityLog`) | Dialect-only helper `pg.GenRandomUUID()` (or a core semantic `UUID` if cross-dialect format is pinned) | No v0.3.11 helper; PG 13+ built-in (`squill.Cast[string](..., "text")` in the hub). MySQL `UUID()`, SQLite `uuid()`, Oracle `SYS_GUID()` returns 32 uppercase hex without hyphens, so a portable helper needs normalization and conformance; otherwise PG-only + gap entry |

**Three tiers, one rule (dialect is data, no `d.Name()` branches):**

1. **Core semantic helper + function matrix** - lives in the root `squill`
   package next to `features.go` (e.g. `func_matrix.go` + existing `funcs.go`).
   The call site says *what* the function means (`squill.Least(a, b, c)`,
   `squill.DateTrunc(squill.DateDay, ts)`), and the dialect's matrix cell says
   *how* to render it:
   - `SupportNative` with the cell's dialect spelling / arg order (the `LEAST`
     -> SQLite `min` case only if NULL semantics actually match - here they do
     not, so that cell cannot be a plain native alias);
   - `SupportEmulated` only for a deterministic rewrite with identical results
     (existing rule: `ILIKE` -> `LOWER() LIKE LOWER()`, `Filter` -> `CASE WHEN`);
   - `SupportNone` -> `*UnsupportedError` from `ToSQL`, never a silent
     rewrite.
   Existing core helpers (`Coalesce`, `NullIf`, `Round`, `Lower`/`Upper`, `Sum`,
   `Avg`, `Max`, `Min`, ...) move onto the same matrix (same rendered SQL) so
   there is one table, not two.
2. **Dialect-only helpers** - stay in `pg`, `mysql`, `sqlite`, `oracle` for
   functions with no cross-dialect meaning (`pg.ToChar`,
   `pg.JSONBArrayElementsText`, `oracle.ToDate`, ...). Tag the node with the
   owning dialect so rendering the helper through another factory fails closed
   at `ToSQL` instead of emitting PostgreSQL syntax to MySQL. The mechanism,
   inventory (42 helpers as of `0.4.1`), failure classes and the retrofit plan
   are in [`dialect-ownership.md`](dialect-ownership.md): a root-package
   `Owned(owner, helper, expr)` node (wrapper packages cannot implement `Expr`),
   owner identity by dialect value, and a `*DialectMismatchError` naming helper,
   owner and render dialect. Existing helpers (`pg.Now`, `pg.Ago`, `pg.AnyOf`,
   `oracle.ToDate`, `sqlite.Ago`, ...) are untagged today: retrofitting them
   turns wrong-factory use from silent/wrong SQL into an error - a fail-closed
   fix, but a behaviour change to document, test and note in the release. Mark
   them in the function matrix as native to that dialect only, so a port report
   flags them.
3. **Escape hatch** - `squill.Func[T](name, args...)` stays the validated
   long-tail call (identifier check + bound args). It is deliberately outside
   the matrix: portability is caller-owned, and a 0.5 retarget report should
   mark any `Func` call as "unknown portability".

**Policy: a gap register, not a name translator.** A cell is `SupportNative`
only when the dialect function has the same documented semantics as squill's
helper (NULL handling, argument count/order, types, time zone/locale
behavior). When semantics differ, the function is not silently mapped to a
similarly named one. It goes into the gap register with one of:

- **defined squill semantics + tested emulation** - when one rule can be pinned
  and rewritten exactly on the target dialect; or
- **`SupportNone` / dialect-only helper + a valid alternate** recorded for the
  port report - an expression or another helper that preserves the caller's
  intent, chosen explicitly by the developer.

Examples:

- `concat`: PostgreSQL `concat` ignores NULL arguments; MySQL `CONCAT` returns
  NULL if any argument is NULL; Oracle `CONCAT` takes only two arguments;
  SQLite `concat()` is 3.44+ and `||` has its own NULL behavior. Not a portable
  core helper by default -> `pg.Concat` for PostgreSQL and a gap entry with
  alternates; only add explicit semantic names (`ConcatStrict` /
  `ConcatIgnoreNulls`) if a real port needs them, with tested cells.
- `least`: PostgreSQL ignores NULLs; MySQL/SQLite propagate NULL -> no
  name-alias to SQLite `min(a,b)`; explicit semantic variant or dialect-only
  `pg.Least` + gap entry.
- `to_char`: format grammar differs per dialect -> dialect-only helper,
  manual rewrite recorded.

Recommended default for `least`: define it with **ignore-NULL** semantics
(PostgreSQL native; MySQL and Oracle `LEAST` and SQLite scalar `min` propagate
NULL, so they are `SupportNone` + gap entry). Do not map
it to MySQL `LEAST`/SQLite `min(a,b)` (they propagate NULL) and do not build an
emulation until a conformance case proves one; the aggregate `Min` is not an
alternative for scalar arguments.

This matches the port practice so far: collect the functions that cannot be
carried over unchanged, keep a still-valid alternate, and never guess a
translation. The 0.5.x retarget report prints the gap entry (function, source
-> target, reason, alternate) and requires an explicit choice.

**How the matrix is wired:**

- Core defines a semantic function id per helper (`FunctionCoalesce`,
  `FunctionLeast`, `FunctionDateTrunc`, ...) and a table
  `funcSupport map[dialectID]map[Function]funcCell`, where the cell carries the
  support level and the dialect-specific emitter (spelling, arg order, or
  `name` for the simple case). This mirrors `featureSupport` in
  `features.go`.
- A semantic call node (`funcCall{fn, args}`) resolves the cell through the
  built-in table or a custom dialect's `.Functions` cells (see the settled
  design above); hand-written external `Dialect` implementations keep compiling
  with no hook and use the documented fallback. The `paramBudget` catch is real:
  an interface with unexported methods can only be satisfied inside package
  `squill`, so no unexported hook is documented as external opt-in.
- Tests enforce a complete matrix: every core function has a cell for every
  built-in dialect, behavior tests match the cell, emulated cells get
  real-engine conformance (including the NULL/edge semantics that caused the
  difference), and README/reference tables are generated or checked from the
  matrix just like `features.go`.
- Introspection: expose the matrix (e.g. `squill.FunctionSupport(fn, dialect)`
  / the generated support table) so the 0.5.x retarget/portability analyzer can
  answer "does this statement port to SQLite?" per function: native/emulated
  OK, unsupported or dialect-only -> report the exact function; `Func` calls ->
  unknown portability. Non-native cells can carry a short reason and a valid
  alternate (the gap register) for that report; the analyzer never rewrites
  automatically.
- Formats/units/paths remain code constants validated by each helper (typed
  unit enum or allowlist, bound or inlined per helper), never free text from
  requests.
- Interop papercut found while applying the `coalesce` line: helpers that take
  `Value[T]` (e.g. `Coalesce`, `Round`, `Add`) do not accept the `*Agg[T]`
  returned by `Sum`/`Avg`/`Count` without `.Value`, because Go embedding is not
  assignability and type inference cannot flow through it. Passing `.Value` is
  the documented pattern (see `Case` docs); an aggregate-friendly API is an
  optional design question, not required for 2.7.

Start with the functions the port actually needed (the table above), then grow
by usage (date/time, JSON/JSONB and SRFs, string, math, regex, aggregate/window
extras). Wrappers call the same rendering path as `Func`, so PostgreSQL SQL for
the hub queries stays equivalent; the `coalesce` line now uses
`Coalesce(Sum(...).Value, int64(0))` and renders the same `COALESCE(SUM(...),
$n)`. Hub impact: after the matrix, `least`/`date_trunc` become core semantic
helpers with PG cells and `to_char`/`jsonb_array_elements_text` become `pg.*`
dialect-only helpers; all 13 string `Func` calls disappear and a future dialect
port fails or reports at `ToSQL`/tooling time instead of at runtime.

### 2.8 Typed DML assignments (field-based SET / INSERT / upsert assignments) - **in scope for `0.4.3`** - **landed on `main`**

Shipped decision: a typed field builds the assignment descriptor —
`f.Assign(v)` (bound, T-checked, and checked-domain validated for
`NewFieldChecked`), `f.AssignExpr(expr)` (SQL expression, nil fails closed),
`f.ExcludedAssign()` and `ExcludedField(f)` (proposed-row reference). The
column name comes from the field; a zero or derived Value fails closed at
`ToSQL`. Consumers: `UpdateBuilder.Assign(assigns...)` (alongside `Set`),
`InsertBuilder.Row(assigns...)` (derives the column list on the first row,
fails closed on a mismatched order/length or an empty call),
`InsertBuilder.OnConflictFields(fields...)` (heterogeneous typed fields via
`Name() string`), `UpsertBuilder.DoUpdateFields(fields...)`. Single-table UPDATE
and upserts render the same unqualified quoted column as `Set(f.Name(), v)`;
MySQL `UPDATE ... JOIN` qualifies from the field's table/alias, PostgreSQL
`UPDATE ... FROM` stays unqualified. `Set(col string, any)` and
`Assign(col string, any)` are unchanged. Nullable timestamps use a pointer field
(`Field[*time.Time].Assign(nil)` binds NULL) or
`AssignExpr(squill.Null[time.Time]())`. Tests are parity tests against the
string API across all five dialects plus the fail-closed cases.

Evidence from the hub `user.go` port (`internal/integration/database/user.go`):
typed fields exist (`userColRoles`, `userColAuthResetAt`, ...) but every update
dereferences them back to strings:

```go
q := pg.Update(usersTbl).
	Set(userColRoles.Name(), roles).
	Set(userColAuthResetAt.Name(), pg.Now()).
	Set(userColUpdatedAt.Name(), pg.Now()).
	Where(userColEmail.Eq(email))
```

`Where`/`Select`/`Returning`/`OrderBy` take typed fields, but the assignment
surfaces take strings: `UpdateBuilder.Set(col string, val any)` and upsert
`Assign(col string, val any)`, `InsertBuilder.Columns(cols ...string)`,
`OnConflict(target ...string)`, `DoUpdate(cols ...string)`,
`Excluded[T](col string)`. `.Name()` is the correct interim bridge (the field
owns the column text and `Set` quotes it), but nothing checks the assigned
value's type or that the column belongs to the target table:
`Set(userColRoles.Name(), 123)` compiles, and `.Name()` drops table/alias
qualification needed by MySQL `UPDATE ... JOIN`.

`user_credential.go` is the strongest case: `UpsertUserCredential` makes 22
`.Name()` calls across `Columns` (9), `OnConflict` (2) and five
`DoUpdateSet(Assign(..., Excluded[any](...)))` items, and `Columns`/`Values`
are positionally coupled (only a render-time count mismatch is caught):

```go
pg.InsertInto(credTbl).
	Columns(credColUserEmail.Name(), credColProvider.Name(), /* ...9 columns */).
	Values(userEmail, provider, /* ...9 positional values */).
	OnConflict(credColUserEmail.Name(), credColProvider.Name()).
	DoUpdateSet(
		squill.Assign(credColCiphertext.Name(), squill.Excluded[any](credColCiphertext.Name())),
		// ...4 more field pairs, then updated_at = pg.Now()
	)
```

`activity_log.go` repeats the pattern on INSERT: `InsertActivityLog` makes 10
`.Name()` calls in `Columns` paired with 10 positional `Values` (order/length
mismatch only fails at render), and builds the id with
`squill.Cast[string](squill.Func[string]("gen_random_uuid"), "text")`. A typed
row (`InsertInto(activityTbl).Row(actColID.AssignExpr(...), ...)`) covers both;
the UUID function is a 2.7 helper (`pg.GenRandomUUID`). `email_report.go` adds
4 more `.Name()` calls in `UpsertEmailConfig`'s `Columns` + positional
`Values` (delete-then-insert, two separate db-rest calls).

Candidate API (additive; one assignment descriptor shared by UPDATE/INSERT/upsert):

```go
// Field/Value[T] gains typed assignment constructors (or free functions):
userColRoles.Assign(roles)               // bound value, T-checked
userColAuthResetAt.AssignExpr(pg.Now())  // expression: Now, Excluded, Raw, ...

q := pg.Update(usersTbl).
	Assign( // new method; Set(col string, val any) stays
		userColRoles.Assign(roles),
		userColAuthResetAt.AssignExpr(pg.Now()),
		userColUpdatedAt.AssignExpr(pg.Now()),
	).
	Where(userColEmail.Eq(email))
```

- Reuse the existing `Assignment` type (today upsert-only, `Assign(col string,
  val any)`): a field-based constructor feeds `DoUpdateSet` unchanged, and new
  `Update.Assign(assigns...)` / insert-row form (`InsertInto(t).Row(assigns...)`
  or `Assign(assigns...)`) share the same node.
- Column text (and optional alias qualifier) comes from the `Field`'s table
  metadata. Single-table UPDATE renders the same unqualified quoted column as
  `Set(f.Name(), v)`, so generated SQL is unchanged; MySQL multi-table update
  can qualify from the field alias.
- Go methods cannot introduce type parameters on a non-generic builder, so
  `OnConflict(target ...string)`, `DoUpdate(cols ...string)`,
  `Excluded[T](col string)` need field-based companions (`OnConflictFields`,
  `DoUpdateFields`, `ExcludedField(f)`) or go through the assignment descriptor
  where possible.
- Typed row form covers the upsert: `InsertInto(credTbl).Row(
  credColUserEmail.Assign(userEmail), credColProvider.Assign(provider), ...)`
  with `OnConflictFields(credColUserEmail, credColProvider)` and a field-based
  `Excluded` (e.g. `credColCiphertext.ExcludedAssign()` or
  `AssignExpr(field, ExcludedField(field))`) removes the 22 `.Name()` calls and
  the column/value positional coupling in `user_credential.go`.
- Keep bound nil distinct from zero values: `RestoreUser` does
  `Set(userColDeletedAt.Name(), nil)` which binds NULL as a parameter and is
  correct; a typed `Assign` cannot take an untyped nil for a non-pointer `T`, so
  keep an explicit path rather than forcing a zero `time.Time`: a
  `Field[*time.Time]` accepts nil, a `Field[time.Time]` uses
  `AssignExpr(squill.Null[time.Time]())`.
- Optional convenience: a typed `Event`/`Now` helper for `updated_at =
  pg.Now()` is already covered by `AssignExpr(pg.Now())`; no extra special case.
- Tests: render parity with `Set(f.Name(), v)` across all five dialects, nil
  assignment, malformed/unknown field (zero `Field` fails closed), MySQL
  qualified update, upsert `ExcludedField`, and the five hub `user.go` UPDATEs
  (`UpdateUserRoles`, `SoftDeleteUser`, `RestoreUser`, `BulkSoftDeleteUsers`,
  `BulkRestoreUsers`) ported with identical SQL.
- Agent rule (see the 0.8.x idea): flag string literals passed to `Set`,
  `Columns`, `OnConflict`, `DoUpdate`, `Assign`, `Excluded` when a typed
  `NewField` with the same column name exists; prefer the typed assignment (or
  `.Name()` in the interim).

### 2.9 Checked column metadata / value ranges - **in scope for `0.4.3`** - **landed on `main`**

Shipped decision: `NewFieldChecked[T](table, name, squill.SQLType)` (new
constructor; `NewField` unchanged) with `SQLInt2`/`SQLInt4`/`SQLInt8`,
`SQLUint8`/`SQLUint16`/`SQLUint24`/`SQLUint32`/`SQLUint64`, `SQLVarchar(n)` and
`SQLChar(n)`; `numeric(p,s)` is not modelled yet. Validation runs at `ToSQL` in
the comparison nodes (`binaryExpr` for the six comparison operators,
`betweenExpr`, `distinctExpr`, `inExpr` including chunked IN) whenever the lhs is
a checked column and the rhs is a bound value, so every listed typed path is
covered without changing method signatures. Errors name the column and SQL type
and never echo the bound value (e.g. `column "retry" (int4): value out of range
for int4`) and return empty SQL/args; non-integer values (string/float/nil) and
non-text values for text domains fail closed too; the value is only named by its
Go type. A named Go integer kind is accepted via
`reflect.Kind`; the zero `SQLType`, `SQLVarchar(0)` and negative lengths fail
closed. Fields without metadata bind exactly as before; generated `schema.go`
emission of checked fields is an optional follow-up (`gen` unchanged here).

Hand-written fields lose the real column width: the hub declares
`NewField[int64]` (e.g. `retry` in `bau_analytics.go`) even where the column is
likely `integer`/`int4`, so a value above 2^31-1 compiles and is only rejected
by PostgreSQL at execution (or silently truncated by MySQL in non-strict mode).
`Field[T]` currently carries only the Go type `T` and table/column name -
`columnNode` has no SQL type metadata.

Codegen already reflects the real column type through the type maps
(`catalog/codegen/postgresql.json`: `smallint/int2` -> `int16`,
`integer/int4/serial` -> `int32`, `bigint/int8` -> `int64`; MySQL
`tinyint/smallint/mediumint/int/bigint` -> `int8/int16/int32/int32/int64`;
SQLite `integer/int/bigint` -> `int64`; Oracle `number/integer` -> `string`,
so no integer range there). Candidate: optional SQL-type metadata on a field
(explicit checked constructor or generated `schema.go` carrying the type-map
entry) so squill can fail closed at `ToSQL` when a bound value is out of range
for the actual column:

```go
// optional metadata (name TBD), or emitted by squill-gen; a new constructor,
// because adding a parameter to NewField would break existing call sites
retry := squill.NewFieldChecked[int32](tbl, "retry", squill.SQLInt4)
// retry.Eq(math.MaxInt64) -> compile error (int64 vs int32)
// the Go type may be wider than the column: the SQL type still checks the value
wider := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)
// wider.Eq(5_000_000_000)
//   -> ToSQL error: column "retry" (int4): value out of range for int4
```

- Validate on the typed paths where the value is linked to the field:
  `Field.Eq/Ne/Gt/Gte/Lt/Lte/In/Between`, `Val` if associated, and the §2.8
  typed assignments (`f.Assign(v)` / `AssignExpr` skipped when the RHS is an
  expression). Untyped `Values(...)`, `Set(col string, any)` and raw
  `Func`/expression results have no column link and remain server-checked.
- Scope of checks: integer widths (int2/int4/int8, unsigned variants where the
  dialect/type map records them), optionally varchar/char length and
  numeric(p,s) syntax/scale; only where metadata is known. No metadata ->
  unchanged behaviour (additive), never guess.
- Out-of-range is a render error from `ToSQL` naming column and expected SQL
  type, never the bound value (fail closed, like the parameter budget); no panic
  and no silent
  truncation. Dialect differences (SQLite INTEGER is 64-bit; Oracle NUMBER maps
  to string) come from the dialect type map/cells, not from `d.Name()` checks.
- Not in scope: CHECK/FK/NOT NULL constraint enforcement, evaluating
  expressions at build time, validating values that come from other columns.

### 2.10 `Cast` value/SQL ambiguity - **in scope for `0.4.2` (hardening)** - **landed on `main`**

Shipped decision: `Cast` and `CastType` now convert with the value rule —
an `Expr` operand renders as SQL as written, and **every other Go value,
including a plain string, is bound** (`CAST($1 AS timestamp)`). No second
constructor (`CastVal`/`CastExpr`) was added; `Raw(s)` is the explicit SQL form.
Callers that relied on the accidental raw-string behaviour must wrap the string
in `Raw(s)` (behaviour change, noted in the release). Tests pin bound args for
string/int/bool, an injection-shaped string staying an argument, and `Raw`
rendering raw.

Found in the recap port: `squill.Cast[time.Time](bucket, "timestamp")` with a Go
`string` `bucket` renders `CAST(2026-01-02 AS timestamp)` as **raw SQL**
(`toExpr` treats plain strings as `rawExpr`), not a bound value. The correct
form is `squill.Cast[time.Time](squill.Val(bucket), "timestamp")`, and the
mistake is an injection-shaped bug that only shows in the rendered SQL.

Scope:

- Make the ambiguous plain-`string` input fail closed, or split the API
  explicitly: a value position that always binds (`CastVal[T](v any, typ)` /
  `CastValue`) and a raw/expression form (`CastExpr` / `Expr`-only `Cast`).
  Decide whether `Cast` itself rejects a plain `string` at `ToSQL` with a
  message pointing at `Val(s)` (value) or `Raw(s)` (SQL) - a security hardening
  change for callers that relied on the accidental raw-string form.
- Keep `sqlType` as a validated code constant (unchanged).
- Do not fix this by changing plain strings globally in expression positions
  (see Non-goals): `Where("deleted_at IS NULL")`, `GroupBy("grp")`,
  `Func("name", ...)`, `Raw` remain deliberate raw-SQL slots.
- Tests: `Cast[T](v, typ)` for every scalar kind renders a bound parameter
  (`CAST($1 AS timestamp)`), string stripping/quoting inputs cannot become SQL,
  `Raw(s)`/`Expr` forms still render raw; matrix check asserts args contain the
  string. Reproduce the reported bug first (`squill_friction_test.go` style),
  then fix.

### 2.11 Nested `Op`/predicate operands - **in scope for `0.4.2` (hardening)** - **landed on `main`**

Shipped decision: `Op` parenthesises an operand that renders without its own
outer parentheses (`binaryExpr`, `condList`, `IN`/`IN` subquery, `LIKE`/`ILIKE`,
`NOT`, `IS NULL`/postfix tests, `IS DISTINCT FROM`, `EXISTS`, quantified
comparisons, row-IN, chunked IN). Atomic operands, arithmetic, casts, CASE,
subqueries, functions and nested `Op` are byte-identical. No `EqBool` helper was
added: `Op(predicate, "=", flag)` is now grouped correctly; boolean-in-arithmetic
still cannot be rejected without type inference and stays server-checked. Tests
cover comparison/LIKE/IN/IS NULL/NOT/OR operands plus the unchanged atomic and
arithmetic cases.

Found in the recap port: `squill.Op(iteration.Eq(1), "=", f.ScenarioFTR == "true")`
renders `("iteration" = $6 = $7)` - a chained comparison, invalid SQL (and only
caught by inspecting the render). `binaryExpr`/`opExpr` do not parenthesise
nested operands, and there is no typed "boolean expression = bool" helper for
tri-state flag filters (`CantBeAutomated`, `ScenarioFTR`).

Scope:

- Parenthesise nested compound operands in `Op`/`binaryExpr` according to
  precedence (or conservatively parenthesise any non-atomic operand), so
  `(a = b) = c` is emitted when that is what the caller built; keep the current
  flat SQL for atomic operands.
- Consider a typed `EqBool(expr, bool)` / `IsTrue`/`IsFalse`-style helper (or
  document the `Case`/branch form) so boolean-flag filters do not reach for
  `Op(predicate, "=", bool)`; SQLite/MySQL/Oracle boolean representations need
  dialect cells if a helper emits them.
- Where an operand is already a boolean predicate and the surrounding operator
  cannot take a boolean (e.g. `=`, `+`), fail closed with a clear render error
  rather than emitting invalid SQL; add tests for nested comparisons,
  arithmetic precedence, and every comparison operator.
- Not a blanket typed-expression system: `Expr` is intentionally untyped at the
  boundary; this is a precedence/render-safety fix plus optional boolean
  helpers.

### 2.13 `FromSelect()` + `OnConflict()` - worker-report candidate, not scheduled

The worker report (`recap.go`) upserts a cursor with `INSERT … SELECT … ON
CONFLICT (kind) DO UPDATE`, which `InsertBuilder` currently rejects ("upsert
with FromSelect() is not supported"). PostgreSQL and SQLite accept that form
directly (the ON CONFLICT tail can follow the SELECT source); MySQL's
`AS new_row` alias is VALUES-only, so its SELECT form needs different column
references; Oracle's MERGE needs a SELECT source instead of the row UNION ALL.
Scope decision pending: start with PostgreSQL/SQLite, keep MySQL/Oracle failing
closed or implement separately, add a conformance case per dialect. Not part of
the current `0.4.3` batch.

### 2.14 `RawSQL` / external `StatementKindOf` hint - design only

`StatementKindOf(RawSQL(...))` is `KindUnknown` by design; the report's auth
routing treats raw reads as writes as a result. Do **not** guess the kind from
the first SQL keyword (a `WITH del AS (DELETE …) INSERT` proves prefix checks
lie). If needed, add an explicit opt-in hint (a wrapper or constructor carrying
`StatementKind`, or an exported optional kind method so external statements can
declare themselves read-only). Default stays `KindUnknown`.

## 3. Non-goals

- Changing `Raw` semantics or removing the escape hatch.
- Accepting bare `int` in `GroupBy`/`OrderBy` (`invalidExpr` stays - use
  `Ordinal`).
- An alias-based `GroupBy` helper that hides PostgreSQL's input-column
  precedence.
- Adding methods to the exported `Statement` interface (breaking for external
  implementations).
- Any `apimicro-testing-hub` / db-rest-specific code in core.
- Automatic bind dedup on positional `?` dialects.

## 4. Acceptance (candidate DoD)

- Additive only: no existing public signature changes; `Statement` unchanged.
- Dialect-dependent behavior goes through `features.go` cells with behavior and
  coverage tests; README matrix regenerated
  (`SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync .`).
- `docs/reference.md` and `docs/security.md` updated for every new public
  surface (Ordinal validated integer, literal NULL, bind-reuse boundary, output
  refs); catalog remains 230/230 (no new SQL construct forms unless a new one is
  actually added, then flip the row).
- `go test -race ./...` green, coverage floors hold, real-engine conformance
  scripts cover ordinal/NULL rendering where the engine supports it.
- Re-run the hub BAU analytics matrix against the candidate: 8 `Raw` sites
  become 0 with 2.1 + 2.2; placeholder/param invariant passes; parameter counts
  drop per 2.3/2.4; db-rest request shape unchanged.
- Release mechanics only after explicit approval: `docs/release-notes/v0.4.2.md`
  (template: no version heading, one line per change, Diff link),
  `CHANGELOG.md` `[Unreleased]` -> `[0.4.2] - <date>`, roadmap status
  `released (v0.4.2)`.
