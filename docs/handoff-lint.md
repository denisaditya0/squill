# Handoff - static analysis / `squill-lint` (candidate, later release)

Status: **candidate** - later release, optional separate module/CLI. Core stays
zero-dependency and its render behavior is unchanged; the linter is an
enforcement/authoring layer, not a new query API.

## 1. Motivation

Go has no compile-time struct-field introspection (struct tags are runtime
metadata; generics cannot select fields), so squill's compile-time `Field[T]`
safety stops at hand-written/token boundaries. The port reviews also found
repeated footguns that compile fine and fail only at render/server time:

- `NewUnqualifiedField` used with joins/multiple sources/nested derived tables
  (ambiguous SQL, or silently wrong scope);
- duplicate output names in a projection (`SELECT a.id, b.id` without aliases),
  which a `map[string]any` transport collapses;
- redundant escape hatches: `Func("coalesce", ...)` where `Coalesce` exists,
  `Set(f.Name(), v)` where typed `Assign` exists, string column literals where
  a `NewField` exists;
- `HasPrefix("SELECT")` read/write guessing where `StatementKindOf` exists;
- drift between `db` tags / map key strings and the real schema/columns.

A linter catches these at `go test`/CI/IDE time and gives agents a fast,
mechanical signal without adding runtime reflection or an ORM.

## 2. Shape

- **Separate module / tool** (`squill-lint`, e.g. `cmd/squill-lint` in a tools
  module, or a stdlib-only test package in service repos) so the main squill
  module keeps zero third-party dependencies. Using
  `golang.org/x/tools/go/analysis` is fine in the tools module.
- **Two integration modes:**
  1. **Test mode (default for services)** - a `tools/lint` test package runs in
     `go test ./...`; syntactic rules need only `go/parser`/`go/ast` (no deps),
     type-aware rules can use `x/tools` from the tools module. Diagnostics are
     `file:line: message` via `t.Errorf`, so the existing "always run tests"
     workflow enforces it. No extra command.
  2. **Vet mode** - `go vet -vettool=$(go env GOPATH)/bin/squill-lint ./...`
     for CI/editors/pre-commit. Note `go test` only auto-runs the built-in vet
     subset and `go build` never runs analyzers; a custom `-vettool` needs its
     own step unless the test-mode wrapper above is used.
- Generated code is skipped by default; allowlist/`//nolint` comments for
  intentional cases (e.g. a single-source statement where unqualified is
  correct). Reports never include bound values.

## 3. Rule set

Start with high-signal syntactic/AST rules, add type-aware rules in the tools
module:

1. **Scope / ambiguity**
   - `NewUnqualifiedField` used in a query with JOINs, multiple FROM sources,
     or nested derived tables -> suggest `SubqueryAs(...).Field[T]`/`Ref` or a
     table-qualified `Field`.
   - Duplicate output names in a `Select`/`Union`/derived projection without
     explicit `As` aliases -> require an alias (map-row collision guard).
   - `Existing(...)` outside an upsert update `Where`; `Excluded` outside an
     upsert assignment (where statically visible).
2. **Redundant / risky escape hatches**
   - `Func("coalesce"/"lower"/"upper"/"nullif"/"round"/...)` for names that
     have a typed helper (use the 0.4.2 function matrix as the registry).
   - `Cast[X](plainString, ...)` / plain strings in expression-only slots where
     the helper now binds values (`Index`, `Cast`, `CastType`); `Op` with a
     boolean-predicate operand (`Op(col.Eq(1), "=", b)`); `Raw`/`RawSQL` text
     not provably constant (non-constant arguments or concatenation).
   - `IN` over the dialect's list/bind budget where `InChunked` applies (static
     literal lists only; dynamic lists documented instead).
3. **Typed DML / API alternatives**
   - `Set(f.Name(), v)` / `Assign(f.Name(), v)` where typed `f.Assign(v)` /
     `AssignExpr` exists; string column literals in `Columns`/`OnConflict`/
     `DoUpdate`/`Excluded` where a `NewField` symbol with that column exists.
   - `strings.HasPrefix(..., "SELECT")`-style read/write classification where
     `StatementKindOf`/`KindSelect.ReadOnly()` is available.
   - Dialect-only helpers used through a different factory where statically
     visible (runtime `Owned(...)` already fails closed).
   - Builder mutation/`Clone`: package-level or constructor-returned builder
     mutated in more than one place (template reuse needs `base.Clone()`).
4. **Schema/tag consistency (optional, when metadata is provided)**
   - `NewField` column names/types against generated schema or a checked-in DDL
     snapshot; `db:"..."` tags on row structs unique and present in the table;
     map-row key literals (`r["ciphertext"]`) matching a column; stale
     generated `schema.go`/`rows.go`/`Fields` (`go generate` drift check).

Rules that need semantic/type information (generic `Field[T]` types, alias
tracking, `SubqueryAs` handles) use `go/types`/`go/packages` in the tools
module; purely syntactic rules stay available in the zero-dep test package.

## 4. Non-goals

- Compile-time struct introspection or runtime reflection in core (codegen is
  the single-source answer; reflection is only for row decoding/mapping).
- Database introspection or SQL execution; no network/credentials.
- Auto-rewriting non-mechanical code: `SuggestedFixes` only for safe local
  rewrites (`Func("coalesce", ...)` -> `Coalesce(...)`, `.Name()` -> typed
  `Assign` where unambiguous); never silently change semantics.
- Banning `Raw`/`Func` outright - they remain documented escape hatches, the
  linter only flags redundant/unsafe use.
- Adding third-party dependencies to the main `squill` module.

## 5. Acceptance

- Tool lives outside the core module (or as a test-only package using stdlib
  AST); `go.mod` of core unchanged, zero new deps.
- Analyzer unit tests with `analysistest` fixtures per rule (positive, negative,
  intended-use allowlist); diagnostics are file:line, never leak values.
- Hub/worker adopt a `tools/lint` test package so `go test ./...` enforces the
  rules; CI optionally runs `go vet -vettool`.
- Rules cover the concrete violations found in the hub/worker ports (unqualified
  subquery fields, duplicate output names, redundant `Func`/string columns,
  `HasPrefix("SELECT")`, schema/tag mismatch); docs (`reference.md`,
  `security.md`, AGENTS/playbook) updated.
- No core API or render behavior change; `go test -race ./...` unaffected.
