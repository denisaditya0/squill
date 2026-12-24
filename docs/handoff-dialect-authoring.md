# Handoff - custom dialect authoring completion (implemented on main, prerequisite for `0.7.0`)

Status: **implemented on main** - additive candidate prerequisite for `0.7.0`
dialect expansion; fold into `0.7.0` or ship as an earlier additive patch after
explicit approval. `ToSQL`, the `Statement` interface and the `Dialect`
interface are unchanged; no global registry is added and no dialect name is
ever branched on.

## 1. Motivation

`NewDialect` and `DeriveDialect` are the supported path for community engines
such as MariaDB, SQL Server and DuckDB. Two classes of friction remained:

1. Some capability data existed inside the built-in `dialect` struct but had no
   exported setter, so a from-scratch custom dialect silently lost it or could
   declare a native feature cell with no data behind it.
2. `DeriveDialect` was documented primarily as a function-cell overlay, even
   though it copies every base hook. Near-compatible engines (MariaDB from
   MySQL) also needed a display-only rename so errors and diagnostics name the
   target engine.

This slice removes that friction without adding new SQL rendering paths.

## 2. Scope (implemented)

### 2.1 New `DialectBuilder` setters

All setters apply to both `NewDialect` and `DeriveDialect`:

- `PaginationTies(fn)` - `FETCH ... WITH TIES` paginator; same uint64
  numeric-literal contract as `Pagination`.
- `Name(name)` - display-only rename. It does not change the dialect `id`, so
  owned-helper family matching and `pg.*`/`mysql.*`/`sqlite.*`/`oracle.*`
  compatibility are unchanged. Empty/blank names are rejected.
- `ParamBudgets(maxParams, maxInList)` - optional server caps; `0` means no cap,
  negative values are rejected. Enables fail-closed render checks and
  `InsertBuilder.Chunked` / `InChunked` for the custom dialect.
- `RegexTilde()` / `RegexFunc()` - PostgreSQL operator regex vs MySQL/Oracle
  `REGEXP_LIKE(lhs, pat)`.
- `NullSafeEq()` - MySQL-style `<=>` form for null-safe comparisons when the
  dialect does not render `IS [NOT] DISTINCT FROM` natively.
- `DropIndexOnTable()` - `DROP INDEX name ON table`.
- `LiteralBackslashUnsafe()` - rejects backslashes in inline DDL/StringAgg
  literals, matching PostgreSQL's unknown `standard_conforming_strings`
  posture. It only adds a rejection; it never enables a new literal spelling.

### 2.2 Build-time cell/data cross-validation

`Build` now rejects configurations that would otherwise fail only at query
time:

- `FeatureFetchWithTies == SupportNative` requires `PaginationTies`.
- `FeatureRegexMatch == SupportNative` requires `RegexTilde` or `RegexFunc`.

This is a tightening in the fail-closed direction: a config that previously
built but always returned `*UnsupportedError` now fails at `Build`.

### 2.3 Fail-closed hardening

- `Build` returns an independent copy of the validated dialect, so later
  builder mutation cannot change an already-built value.
- Blank-name builders keep a valid internal dialect, so a chained setter cannot
  panic before `Build` reports the name error.
- Invalid `SupportLevel` values are rejected at `Build`, matching function-cell
  validation.
- `IS [NOT] DISTINCT FROM`, `IS TRUE/FALSE`, `IS [NOT] UNKNOWN`, `ILIKE` and
  `NULLS FIRST/LAST` fail closed on `SupportNone` instead of silently rendering
  their emulations; no built-in dialect declares those cells as `SupportNone`,
  so built-in SQL is unchanged.

### 2.4 `DeriveDialect` positioning

`DeriveDialect` is documented as a general override builder. It inherits every
base hook (ties pagination, budgets, regex style, null-safe equality, literal
spelling, limits and built-in family) and can override any setter, not only
`Functions`. The recommended MariaDB shape is:

```go
mariadb, err := squill.DeriveDialect(squill.MySQL).
    Name("mariadb").
    Build()
```

Add `Functions(...)` only when the engine needs extra or overridden cells.

## 3. Decisions

- **`ToRawSQL` stays closed for `NewDialect`.** Literal spellings are verified
  built-in data with per-dialect escaping rules and fuzz coverage. A custom
  literal writer would be a new security surface and a dedicated design, not
  dialect-authoring convenience. Derived dialects inherit the base's verified
  writer.
- **No exported style enums.** `regexStyle`, `byteaLiteralStyle`, placeholder
  styles and quote fast paths stay unexported; callers select built-in forms
  through setters.
- **No disable/unset semantics for capability hooks.** A derived dialect cannot
  remove an inherited rendering hook yet. `ParamBudgets` is the explicit
  exception: it sets both caps, so a derived dialect must restate an inherited
  cap if it should remain. Revisit hook removal only when a real consumer needs
  e.g. a PostgreSQL-derived engine without `FETCH ... WITH TIES`.
- **No new `Feature` cells, no `AllFeatures` change, no catalog change.**
- **No dialect-name checks.** All new data lives on the dialect instance and is
  consumed through the existing optional interfaces and render context.

## 4. Non-goals

- Custom literal writers, binary literal spellings or statement text limits for
  `NewDialect`.
- Derived-of-derived dialects.
- Promoting MariaDB/SQL Server/DuckDB to built-ins in this slice; that remains
  `0.7.0` work and can now start from the completed authoring surface.
- Changing `Statement`, `Dialect`, `ToSQL`, built-in SQL bytes or the support
  matrix.

## 5. Acceptance (implemented)

- `custom_authoring_test.go` covers every new setter, nil/negative/blank
  validation, native-cell Build errors, ties rendering, both regex forms,
  null-safe equality, `DROP INDEX ... ON table`, backslash-unsafe literals,
  custom budgets with `InChunked`, and `DeriveDialect(...).Name("mariadb")`
  (renamed errors, unchanged base, inherited family).
- Existing custom-dialect, derived-dialect, raw-SQL, budget and support-matrix
  tests stay green; built-in dialects are unchanged.
- Docs updated: `docs/adding-a-dialect.md`, `docs/reference.md`,
  `docs/function-matrix.md`, `docs/security.md`.
- `gofmt -l .`, `go vet ./...`, `go test ./... -count=1`, `-race`, coverage
  floors, README/support-matrix sync, function-matrix docs sync and
  `go run ./cmd/catalog` (230/230) green.
