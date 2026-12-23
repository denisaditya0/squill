# Handoff - derived dialects, user-supplied function cells and factory-mixing errors (implemented on main, planned for `0.4.5`)

Status: **implemented on main** - planned for `0.4.5` (last `0.4.x` core slice
unless a scope moves), additive, awaiting approval/tag. `ToSQL`, the
`Statement` interface and the `Dialect` interface are unchanged; no global
mutable registry is added.

## 1. Motivation

The function matrix is compile-time closed (`func_matrix.go`): `functionSpecs`,
`funcSupport` and `AllFunctions` list only what squill ships, and a custom
dialect built with `NewDialect(...).Functions(...)` only accepts known
`Function` ids (`custom.go:317-320`). Built-in rows cannot be extended.

When an engine has a function squill has not modelled yet (example: PostgreSQL
`GREATEST`) or a cell squill has not verified for that dialect, a consumer has
to wait for a squill release or fall back to `Func[T]("NAME", ...)`, which
renders the name for every dialect with no capability cell and no NULL/type
semantics check. The data is missing, not the mechanism: users should be able
to supply that data themselves on their own dialect instance, while the
built-in matrix stays the verified source of truth.

Separately, once derived dialects exist, a human can accidentally mix
statements built from `pg.Default` and `myPG` in one query. Nested builders
currently render through the outer render context and ignore their own dialect
(`SelectBuilder.writeSQL`, `writeSubquerySQL`), so a nested `pg.Default` query
containing a user-defined function would silently render using `myPG`'s cell.
That mixing case must fail closed.

## 2. Scope (additive)

### 2.1 Derived dialect instances: `DeriveDialect(base Dialect)`

```go
// proposed API shape
ext, err := squill.DeriveDialect(squill.Postgres).
    Functions(map[squill.Function]squill.FunctionCell{
        "greatest": {Level: squill.SupportNative, Name: "GREATEST"},
    }).
    Build()
db := squill.New(ext)
```

- Copies the base dialect's data (quoting, placeholder, pagination, features,
  types, identity/upsert/aggregation styles, built-in function cells, limits)
  and applies explicit overrides; the base value (`squill.Postgres`,
  `mysql.Default`, a `NewDialect` custom dialect) is never mutated.
- No chaining: `DeriveDialect` on an already-derived dialect fails with an
  error; declare all cells in one map. Two derived instances never share
  added cells.
- `Build` validates and copies the user's maps (same rules as `NewDialect`).
- A derived dialect keeps the base **built-in family** for existing owned
  helpers (`pg.*`, `mysql.*`, ...) and gets its **own instance identity** for
  user-owned helpers: `Owned(ext, "myh.Greatest", expr)` matches only that
  instance; `Owned(pg.Default.Dialect(), ...)` matches the base and derived
  PostgreSQL instances.
- Service usage: define `myPG := squill.New(ext)` once and use `myPG.Select(...)`
  etc. instead of `pg.Default` / `pg.Select(...)` for queries needing the
  added cells. `pg`'s convenience starters remain bound to `pg.Default`,
  which keeps the unextended matrix.

### 2.2 User-supplied function ids and cells

- `Functions(map[Function]FunctionCell)` accepts **new user-defined
  `Function` ids** (`Function("greatest")`) in addition to known ids, on
  derived and `NewDialect` dialects.
- Cell rules stay data-only and fail closed:
  - `SupportNative` requires a valid SQL identifier `Name`
    (`sqlNameRe`); rendered as `Name(args...)` with arguments rendered like
    any other expression (values stay bound, no raw SQL interpolation);
  - `SupportNone` may carry `Reason` and `Alternate` (gap entry, render fails
    with `*UnsupportedFunctionError`);
  - `SupportEmulated` is rejected (emulation writers need `ctx` and remain
    built-in only);
  - dialect-only helper ids still cannot be claimed as core helpers; unknown
    names never become raw SQL fragments.
- User-defined ids do not enter `AllFunctions`; `FunctionMatrix()` and
  `FunctionMatrixMarkdown()` remain the built-in baseline. `FunctionSupport(d,
  fn)` on a derived dialect returns its cell (including user ids);
  `FunctionSupport(squill.Postgres, "greatest")` stays `SupportNone`/unknown.
- Resolution order for a derived dialect: its own `Functions` map first, then
  inherited base cells, then the standard fallback (portable functions keep
  their standard spelling only when no explicit base row exists; semantic
  functions fail closed).
- A user-defined id that later becomes a core function id: the derived
  instance's explicit cell stays an instance override for that factory; the
  built-in dialect's verified matrix is unchanged and documented as the
  canonical semantics.

### 2.3 Calling a matrix function by id: `SemanticFunc[T]`

```go
// exported constructor for semantic calls resolved through the matrix
func SemanticFunc[T any](fn Function, args ...any) Value[T]
```

- Same argument conversion as the internal `semanticCall` (`Expr` as-is,
  other values bound with `toValueExpr`).
- A user package can wrap it in a typed helper without a core release:

```go
func Greatest[T any](vals ...squill.Value[T]) squill.Value[T] {
    return squill.SemanticFunc[T]("greatest", vals...)
}
```

- Renders via the same `funcCall`/`resolveFunctionCell` path as `Least` and
  `DateTrunc`; a dialect without a usable cell fails with
  `*UnsupportedFunctionError`, not partial SQL.

### 2.4 Factory-mixing error (fail closed)

- A statement node (builder or `rawStatement`, and CTE/UNION/derived query
  origins where available) rendered inside another statement must have the
  same **dialect identity** as the render dialect:
  - `pg.Default` builder nested inside `myPG` (or vice versa) -> error at
    `ToSQL()` before SQL is returned;
  - `myPG1` nested inside `myPG2` (different derived instances) -> error;
  - two `*DB` values sharing the same dialect value (for example
    `squill.New(ext)` twice with one `ext`, or `pg.Default` and
    `squill.New(squill.Postgres)`) -> allowed;
  - top-level `renderWith(db, stmt)` always matches.
- Identity comparison is exact dialect identity, not family: `pg.Default` and
  `myPG` are both PostgreSQL but are different dialects; built-in family
  compatibility stays for `Owned` helpers and same-family expressions.
- Error shape: reuse `*DialectMismatchError` with `Helper: "nested statement"`
  (or add a dedicated error type; decide in review) naming the origin and
  render dialects. Callers use `errors.As`.
- Not affected/allowed by design: dialect-agnostic core expressions, fields,
  `Val`, `Raw`, and same-family `pg.*`/`mysql.*` owned helpers used inside a
  derived dialect query; only nested statements from a different factory are
  rejected.
- Existing fail-closed paths stay: user-defined function rendered directly by
  `pg.Default` -> `*UnsupportedFunctionError`; user-owned helper on the wrong
  dialect -> `*DialectMismatchError`.
- `Raw` text is opaque and cannot carry a dialect origin; documented as
  caller-owned, unchanged.

## 3. Resolved decisions

- Factory mixing reuses `*DialectMismatchError` with `Helper: "nested statement"`
  naming origin and render dialects (callers use `errors.As`; no new error type).
- CTE queries built from builders carry their own `db` and are checked when
  rendered; raw strings passed via `db.With(name, rawString)` are opaque,
  caller-owned text with no origin tag.
- `DeriveDialect` accepts built-in and `NewDialect` custom dialects as base
  (useful for overlaying cells); re-derivation is rejected, copies are
  explicit, and the base is never mutated.
- `FunctionSupport(d, fn)` answers per-dialect queries (including user ids on
  a derived/ custom dialect); a separate `FunctionMatrixFor(d)` is deferred
  until tooling needs derived rows.
- Collision rule: if a user-defined id later becomes a core id, the derived
  instance's explicit cell stays an instance override for that factory; the
  built-in dialect's verified matrix is unchanged and remains canonical.

## 4. Non-goals

- Global function/dialect registration, mutating `squill.Postgres` or
  `BuiltinDialects()`, or process-wide registries.
- Exposing emulation writers (`SupportEmulated`) to user code.
- User-supplied raw SQL fragments or function names that are not validated
  SQL identifiers.
- Changing `Statement`, `Dialect`, `ToSQL` semantics, built-in generated SQL
  bytes or the catalog (`230/230` unchanged).
- Adding a core `Greatest` helper: that is separate verified-matrix work
  (`FunctionGreatest` + typed `squill.Greatest[T]` with PostgreSQL native and
  `SupportNone` cells where NULL semantics differ). The extension is for
  missing data and dialect-specific extensions, not for replacing verification.
- ORM features, runtime reflection for query building, or new dependencies.

## 5. Acceptance (candidate DoD)

- `DeriveDialect(base).Functions(...).Build()` with validation/copy tests:
  inherit quote/placeholders/features/types/pagination/built-in cells;
  base unchanged; two derived instances independent; re-derivation rejected;
  unknown ids accepted only with valid `SupportNative` name or `SupportNone`;
  `SupportEmulated` rejected; invalid/empty names rejected.
- `SemanticFunc[T]` renders user-defined ids through the matrix; missing cell
  on plain/other dialect returns `*UnsupportedFunctionError`; arguments keep
  binding/placeholder numbering (including nested queries and shared binds).
- `greatest` fixture: derived PostgreSQL renders `GREATEST("score", $1)` with
  the same args as other expressions; plain `pg.Default` fails closed; a
  SQLite/MySQL/Oracle instance without the cell fails closed; gaps
  (`SupportNone`) carry reason/alternate.
- Ownership matrix: derived keeps built-in family so `pg.*` owned helpers
  render; user helper owned by `ext` fails on `pg.Default` and on another
  derived instance; `Owned(pg,...)` matches base and derived PostgreSQL.
- Mixing matrix: nested statement from `pg.Default` inside `myPG` and vice
  versa fail at `ToSQL()` (no partial SQL); `myPG1` inside `myPG2` fails; same
  `ext` from two `*DB` values succeeds; same built-in dialect from two `*DB`
  values succeeds; `Greatest` direct on `pg.Default` remains
  `*UnsupportedFunctionError`.
- Docs: `docs/reference.md`, `docs/dialect-ownership.md`, `docs/security.md`
  (validated identifier is the only new SQL name source; errors name type/id
  not bound values), `docs/roadmap.md`, README, `CHANGELOG`; release notes
  only after approval.
- No new dependencies; `gofmt -l .` empty, `go vet ./...`, `go test ./...`
  (incl. `-race`), coverage floors, README matrix sync, catalog 230/230 green.
