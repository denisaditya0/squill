# Handoff - SQL-first import/advisor (candidate for `0.6.0`–`0.6.3`)

Status: **candidate** - planned as the `0.6.x` line. Scope is **additive**: separate
modules/CLIs, core render behavior and `ToSQL()` semantics unchanged, no core API
breakage, no new dependencies in the main module. The `0.5.x` row-copy slice
folds into `0.6.1` (benefits from generated row structs + import).

## 1. Motivation

`0.5.x` shipped the migration tooling and the shared `squill/schema` parser/codegen
foundation. `0.6.x` turns that foundation into the **inverse of `ToSQL`**: parse
raw SQL into a squill AST and emit Go builder code that rebuilds the statement,
plus a portability/advisor layer and the `squill-lint` static analyzer. This is
the SQL-first import direction the roadmap has reserved since `0.3.0`.

## 2. Release split

| Release | Pillar | Scope |
|---|---|---|
| `0.6.0` | Parser foundation | Extend `squill/schema` DDL lexer into a statement-level parser for the safe subset (SELECT/INSERT/UPDATE/DELETE/VALUES/CTE/UNION). Positioned diagnostics, fail-closed. |
| `0.6.1` | AST → builder emitter | Parse AST → Go builder code. Deterministic gofmt-clean output, reuses `gen/` emission. Round-trip property test against `testdata/sql/corpus`. Folds in the `0.5.x` row-copy slice. |
| `0.6.2` | Portability/advisor layer | Capability-manifest-driven portability reports, `Reason`/`Alternate` from matrix cells, no auto-substitution. |
| `0.6.3` | `squill-lint` | Separate module/CLI, test-mode + vet-mode, full rule set from `handoff-lint.md`. |

## 3. Pillar 1 — Parser foundation (`0.6.0`)

- Tokenizer/lexer shared by DDL and SELECT/DML statements; positions preserved for diagnostics.
- Statements: `CREATE TABLE`/`ALTER`/`DROP` (existing), plus `SELECT`, `INSERT`, `UPDATE`, `DELETE`, `VALUES`, `WITH`/CTE, `UNION`.
- One render pass, top-down: subqueries/CTEs are nodes, never rendered strings (AGENTS rule).
- Fail closed: unrecognized statements/types/constraints → error with source position, never silent skip.

## 4. Pillar 2 — AST → builder emitter (`0.6.1`)

- Maps parsed AST to `squill` builder calls (`db.Select(...).From(...)`, `db.Insert(...)`, etc.).
- Emits Go source, gofmt-clean, deterministic (byte-identical on re-run) — reuses `gen/` emission patterns.
- Uses existing `Field[T]`/`Table`/`Col` generation conventions; unknown types fall back to `[]byte` alias (never silence).
- Round-trip property: `ToSQL(build(parse(SQL)))` == normalized input for the supported subset.

## 5. Pillar 3 — Portability/advisor layer (`0.6.2`)

- Reuses `features.go` capability manifest: `SupportNative`/`Emulated`/`None` per dialect.
- `CheckPortability`-style report: when importing SQL written for PG and targeting MySQL, flag constructs that are `SupportNone`/emulated, with `Reason`/`Alternate`.
- Never auto-substitute alternates; report only.

## 6. Pillar 4 — `squill-lint` (`0.6.3`)

See `handoff-lint.md` for the full rule set. Separate module/CLI, test-mode + vet-mode, `analysistest` fixtures per rule.

## 7. Non-goals

- No ORM, no transaction-control nodes in core, no dialect-name checks in nodes, no `fmt.Sprintf` SQL.
- No auto-rewriting non-mechanical code; `SuggestedFixes` only for safe local rewrites.
- No DB introspection/execution in the linter (no network/creds).
- No SQL transpiler between dialects — portability is reported, not transpiled.
- `0.7.0` dialect expansion (SQL Server/MariaDB/DuckDB) is separate.

## 8. Open questions before tagging

1. **Parser choice**: GoSQLX vs. extending the existing `squill/schema` DDL lexer. Decision gate (driver/dep approval) required.
2. **Module layout**: separate nested module under `import/` or standalone repo? AGENTS says separate nested module only after explicit approval.
3. **Safe subset definition**: which constructs ship in `0.6.0` vs. later (need a documented list; corpus provides the candidate set).