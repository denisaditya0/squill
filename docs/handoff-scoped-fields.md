# Handoff - scoped fields for nested queries/subqueries (shipped in `v0.4.2`)

Status: **shipped in `v0.4.2`** together with the port-feedback batch in
[`handoff-port-feedback.md`](handoff-port-feedback.md) 2.1-2.5 and 2.10-2.11.
Additive:
`NewUnqualifiedField` keeps rendering as it does today and `Subquery(q, alias)`
keeps its `Expr` signature; the work added scoped handles instead of changing
existing ones.

Progress: **2.1 (`SubqueryAs` / `DerivedTable.Field`), 2.2
(projection-name validation + `CTE.Field`) and 2.4 (docs/tests) landed; 2.3
decided as lenient default (below).** Follow-up landed in `0.4.3`: raw-string
projections are recognised when they are plain/qualified/quoted identifiers or
`expr AS alias`; when no projection has a determinable name the handle stays
unchecked instead of reporting `available: none`.

Related: `0.4.2` item 2.6 (typed output aliases) is the same design space for a
single select list; this candidate owns nested/subquery scoping and the
ambiguity question. Source: the `apimicro-testing-hub` BAU analytics port
(`internal/integration/database/bau_analytics.go`, PostgreSQL 15.13 verified).
Read [`AGENTS.md`](../AGENTS.md) first; this document does not relax any rule
there.

## 1. Problem and evidence

The hub port references the deduplicated subquery's projected columns
(`FROM (...) AS "d"`) through ~14 package-level unqualified fields:

```go
bauOutExecution  = squill.NewUnqualifiedField[string]("execution_id")
bauOutService    = squill.NewUnqualifiedField[string]("service")
bauOutCreated    = squill.NewUnqualifiedField[time.Time]("created_at")
// ... passed_test_scenario, failed_test_scenario, retry, taskid, message, ...
```

That renders and runs today **only because the outer query has exactly one FROM
source**. The moment an outer query joins another relation, wraps the subquery
again, or adds a correlated reference, the same names become ambiguous and the
server rejects the statement at execution (`column reference "service" is
ambiguous`) rather than the builder at render time. Nested `UNION ALL` branches
(`bauScenarioAgg`) and drill-downs make this an easy shape to hit.

The current trade is deliberate and pinned:
`unqualified_field_test.go` / `TestUnqualifiedFieldIsAmbiguousInJoins` asserts
that `SELECT "id" FROM "users" INNER JOIN "orders" ...` renders without an error
and leaves detection to the server.

The asymmetry: a physical table has `t.As(alias)` + `NewField(t, col)` and a
CTE has `CTE.Ref() *Table`, both rendering alias-qualified columns. A derived
table / subquery has no handle at all - `Subquery(q, "d")` returns only `Expr`
- so callers fall back to unqualified names.

## 2. Scope options (ordered; pick in implementation review)

### 2.1 Derived-table alias handle (minimum, additive) - **landed on `main`**

Shipped as `squill.SubqueryAs(q, alias) *DerivedTable` with `d.Field[T](name)`
and `d.Alias()`; `d` implements `Expr` so it works in `From`/`Join`, and an
empty alias fails at `ToSQL`.

```go
d := squill.SubqueryAs(dedup, "d") // final name TBD
q := pg.Select(
    d.Field[string]("execution_id"),
    d.Field[time.Time]("created_at"),
).From(d)
// SELECT "d"."execution_id", "d"."created_at" FROM (...) AS "d"
```

- A handle usable both as a FROM source and for field construction, rendering
  `"d"."col"` per dialect (identifier quoting via `c.ident`; Oracle alias
  without `AS` as today).
- Field typing stays the existing `Field[T]`/`Value[T]` surface: `d.Field[T]`
  (or `NewField[T](d, name)` if the handle is a table-like node) so predicates
  and aggregates compose identically.
- Do not change `Subquery(q, alias) Expr`; add the constructor/method next to
  it. A handle returned by `From(subquery).As("d")` is an alternative shape if
  review prefers it.
- Hub impact: replace the ~14 `NewUnqualifiedField` constants with
  alias-qualified fields from the handle; results unchanged, joins/nesting become
  safe.

### 2.2 Projection-aware typed fields (better) - **landed on `main`** (name validation)

Shipped as name validation only: `DerivedTable.Field` and `CTE.Field` check the
name against a builder projection (`As` aliases, bare fields, aliased
subqueries) or a CTE's declared `Columns(...)`, and fail closed at `ToSQL` with
the available names. `T` stays the caller's declaration, as documented below;
`As[T]`/`Output[T]` (the typed alias item 2.6) is still open there. The
single-alias typed form landed in `0.4.3` as `AsOutput[T](expr, alias)`
(`Output[T]` embeds `Value[T]` as an identifier reference to the alias).

- Let a select builder expose typed output fields, e.g. via `Output[T]` from
  `As[T](expr, alias)` (shared with `0.4.2` item 2.6) or
  `SelectBuilder.Field[T](alias)`.
- Look up the name against the subquery's own projection: `As` aliases and bare
  `Field`s (output name = column name), and `Col`/expression items only when
  aliased. Unknown output name fails closed at render, naming the available
  projections.
- `T` is the caller's declaration and is **not** cross-checked: `Field[T]` erases
  `T` at the `Expr` boundary, and the builder has no expression type inference
  (`COUNT(*)`/`SUM(int4)` are bigint on PostgreSQL, `ROUND(numeric)` is numeric;
  `gen` maps column types only, so none of these can be recovered from a
  projection). Checking `T` would mean recording a `reflect.Type` on field and
  projection nodes - a separate decision with allocation and benchmark cost, and
  still wrong for engine-side widening. Document `T` as a caller promise; keep
  `Output[T]` (0.4.2 item 2.6) as the typed form where the caller states it.
- CTE `Ref()` gains the same field helper, honouring `.Columns(...)` when the
  column list is declared (otherwise falling back to the CTE query's projection
  if it is a known builder).
- This is what lets a caller write `d.Field[int64]("runs")` honestly instead of
  `NewUnqualifiedField[any]("last_seen")` on unknown `to_char`/round outputs.

### 2.3 Build-time ambiguity check / strict mode (design decision) - **decided: lenient default**

Decision: keep the lenient default (unqualified rendering unchanged, the pinned
join test stays green) and document the scoped handles as the rule for joins and
nested sources. No strict mode is added now: the ambiguity depends on server
schema (two physical tables can share a column name), the builder only knows
builder-known projections, and flipping the default would change existing SQL
without a writer-side migration. Revisit an opt-in strict flag with a concrete
port request.

The builder knows the number of relations in scope for a `SelectBuilder`
(FROM/JOIN list) and for nested subqueries. Options:

- **Strict mode** (opt-in or new default): reject an unqualified
  `NewUnqualifiedField` at render when the statement has more than one relation
  in scope (JOIN, multiple FROM, nested/scoped sources), naming the field and
  suggesting the alias-qualified handle. Keep single-table UPDATE/DELETE and
  `RETURNING` unqualified by design (`writeReturning` sets `unqualified`).
- **Proven-ambiguity only**: fail only when two known projections expose the
  same name (derived tables/CTEs whose columns are known), leaving unknown
  table schemas alone.
- **Lenient (today)**: keep rendering, rely on the server; only document the
  scoped handles.

Do not silently auto-qualify: choosing a scope for a correlated reference is
ambiguous and would change SQL text. A behaviour change to the default is a
breaking-ish change for callers that rely on the current render (the pinned
join test), so decide explicitly. Whatever is chosen, update
`TestUnqualifiedFieldIsAmbiguousInJoins` to match the deliberate outcome.

### 2.4 Nested-scope documentation and tests - **landed on `main`**

Document the rule:

- one relation in scope -> unqualified names are allowed (noise-free for
  single-table writes and simple outer reads);
- subquery/derived-table outputs -> alias-qualified field from the derived
  handle;
- correlated inner-to-outer references -> outer table/alias handle, never an
  unqualified name;
- `RETURNING` stays unqualified by design.

## 3. Non-goals

- Auto-qualifying or rewriting existing `NewUnqualifiedField` SQL text.
- Changing `Subquery(q, alias)` or `Statement` signatures.
- SQL parsing or live schema introspection for table columns (only
  builder-known projections can be validated).
- ORM-style result mapping (unchanged non-goal).

## 4. Acceptance (candidate DoD)

- Additive only; existing unqualified rendering tests stay green unchanged
  (unless 2.3 deliberately changes strict mode and is approved).
- Render tests for every built-in dialect: alias quoting, Oracle `AS` omission,
  reserved-word columns via the handle, nested/UNION/CTE cases.
- Projection-aware fields: unknown-name error, type-mismatch error, CTE
  `.Columns(...)` and no-columns fallback, unaliased `Field` output name.
- Ambiguity check tests for the chosen mode: single-table write/UPDATE and
  `RETURNING` remain unqualified; JOIN/multiple-source unqualified fails closed
  when strict; derived-table join works with handles.
- Real-engine conformance: a join of two derived tables with same-named columns
  succeeds via alias handles (and would fail with unqualified names).
- Hub matrix re-run against PostgreSQL 15.13: `bau_analytics.go` outer selects
  move from `NewUnqualifiedField` to the derived handle; all 12 queries return
  the same rows; then add a join/nesting case that would have been ambiguous.
- `docs/reference.md` table-row + `docs/security.md` if a new identifier sink
  is added (alias names stay code constants, validated identifier pattern);
  feature cells only if dialect rendering differs; README matrix regenerated if
  cells are added; catalog 230/230 unchanged.
- Release mechanics only after explicit approval: `docs/release-notes/v0.4.2.md`
  (this scope ships inside the `0.4.2` release together with the port-feedback
  items), `CHANGELOG.md` `[Unreleased]` -> `[0.4.2] - <date>`, roadmap status
  `released (v0.4.2)`.
