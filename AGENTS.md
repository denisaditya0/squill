# AGENTS.md

squill is a dialect-first, AST-based SQL query builder for Go. Not an ORM.
Core renders SQL only; `squill/exec` is an optional `database/sql` runner.

Deeper docs: [`docs/reference.md`](docs/reference.md) (public surface + taxonomy),
[`docs/security.md`](docs/security.md) (trust boundaries + checklist),
[`docs/dialect-ownership.md`](docs/dialect-ownership.md) (dialect-only helper ownership + policy),
[`docs/codegen.md`](docs/codegen.md) (codegen spec for `0.3.0`+), [`docs/handoff-0.4.0.md`](docs/handoff-0.4.0.md) (0.4.0 kickoff; released [`0.4.5` derived dialects](docs/handoff-dialect-extension.md); [`0.7.0` custom-dialect authoring prerequisite](docs/handoff-dialect-authoring.md); later [`squill-lint`](docs/handoff-lint.md) with the advisor), [`docs/audit-0.3.7.md`](docs/audit-0.3.7.md) (security/perf audit + dispositions),
[`docs/adding-a-dialect.md`](docs/adding-a-dialect.md),
[`docs/adding-a-node.md`](docs/adding-a-node.md), [`docs/templates/`](docs/templates/),
[`docs/sql-corpus.md`](docs/sql-corpus.md) (raw corpus + local engine-corpus builder),
[`catalog/SOURCES.md`](catalog/SOURCES.md) (construct/function inventory + harvest queries).

The GitHub Pages site (landing page, catalog/progress dashboard, function
matrix/inventories, runnable examples, coverage reports) is **generated on
every push to `main`** by `cmd/site` in the Pages workflow (`go test ... -coverprofile=coverage.out` -> `go run ./cmd/site -out
_site`). No generated HTML lives in the repo; never hand-edit the Pages output.

## Ground rules (do not break)

- All SQL nodes live in the root package `squill`, usually one file per concern
  in the **same directory** (`select.go`, `dml.go`, `expr.go`, new node -> new
  `*.go` file at repo root, not a new subpackage). `Expr`, `writeSQL(*ctx)` and
  `ctx` are unexported on purpose; outside packages compose existing nodes
  (`Raw`, `RawSQL`, builders) instead of implementing new ones.
- Security: user input only ever goes into **value** positions (bound). Table/
  column names come from code-defined `Table`/`Field`; `Raw`/`RawSQL` SQL text
  and function/type names are constants only. Read `docs/security.md` before
  touching escaping, quoting or `Raw`.
- Dialect = data, not `if d.Name() == "mysql"`. Capability decisions go through
  `featureSupport` in `features.go` via `c.d.Support(f)` / `c.d.Supports(f)`.
- Render SQL only through `ctx`: `c.write`, `c.ident`, `c.bind`, `c.fail`,
  `c.unsupported`. Never `fmt.Sprintf` values or identifiers into SQL.
- Values are always bound (`bindVal`, `c.bind`). Only `uint64` pagination
  numbers are inlined, because they are type-safe and avoid Oracle 12.1 bind quirks.
- Emulate only when deterministic (`ILIKE` -> `LOWER() LIKE LOWER()`). Otherwise
  call `c.unsupported(FeatureX)` so ToSQL returns `*UnsupportedError`. Never
  silently drop or approximate semantics.
- Dialect is fixed at construction (`squill.New(d)`, `pg.Default`, ...).
  `ToSQL()` takes no dialect/flavor argument.
- One render pass, top-down: subqueries/CTEs are nodes, never rendered strings.
  Paginated builders use `c.writePaginated` so nested placeholder numbering
  stays continuous (`$1`, `$2`, ...).
- `RETURNING` renders unqualified columns: `writeReturning` sets `c.unqualified`.
- Core has zero third-party dependencies. `squill/exec` imports only core + stdlib.
- Builders build SQL. Transactions/BEGIN/COMMIT belong to `squill/exec`;
  locking clauses (`FOR UPDATE`) belong to builders with Feature cells if they differ.
- `pg/`, `mysql/`, `sqlite/`, `oracle/` are thin wrappers over `squill.New(...)`.

## Where things live

| File / dir | Owns |
|---|---|
| `features.go` | **Single source of truth**: `Feature`, `AllFeatures`, `SupportLevel`, `featureSupport`, `SupportMatrix()`, `SupportMatrixMarkdown()` |
| `dialect.go` | `Dialect` interface, `UnsupportedError`, built-in dialect defs, pagination funcs |
| `context.go` | `ctx`, `render`, `writePaginated` |
| `expr.go` | `Table`, `Col`, `Field[T]`, predicates, `Raw`, `And/Or/Not`, `OrderTerm` |
| `conditions.go` | shared condition lists: `appendConds`, `writeCondList`, `writeCondClause` (WHERE/HAVING/upsert) |
| `predicates_extra.go` | quantified `ANY`/`ALL`/`SOME`, row-value comparisons |
| `select.go` | `DB`, `SelectBuilder` (projection/grouping/order/pagination/locking) |
| `join.go` | join kinds, `joinClause`, `InnerJoin`/`LeftJoin`/`RightJoin`/`FullJoin`/`CrossJoin` (+ `*JoinUsing`, `Natural*Join`), join writer |
| `dml.go` | `InsertBuilder`, `UpdateBuilder`, `DeleteBuilder`, `writeReturning` |
| `ddl.go` | `DropTableBuilder`, `TruncateBuilder` (drop/truncate statements) |
| `index.go` | `CreateIndexBuilder`, `DropIndexBuilder`, `indexItem` (expressions/`DESC`/`INCLUDE`/`USING`/`CONCURRENTLY`) |
| `alter.go` | `AlterTableBuilder`, `ColumnOption`s, `ConstraintKind`, ALTER action writer |
| `create.go` | `CreateTableBuilder`, `ColumnBuilder`, column constraints, `writeColumn`, DDL literals |
| `create_as.go` | `CreateTableAsBuilder` (CTAS / temporary CTAS) |
| `view.go` / `sequence.go` / `schema.go` | `CREATE/DROP VIEW`, `CREATE/DROP SEQUENCE` (+`NextVal`/`CurrVal`), `CREATE/DROP SCHEMA` |
| `cte.go` | `CTE`, `writeWith` |
| `union.go` | `UnionBuilder`, `ValuesBuilder` |
| `grouping.go` | `Rollup`/`Cube`/`GroupingSets`, `Lateral` |
| `statement.go` | `Statement` interface, `rawStatement`, `DB.RawSQL` |
| `exec/` | `Exec/Query/QueryRow`, `WithTx`, `Tx`, `Savepoint/RollbackTo`, `All/Fetch/QueryRowScan`, `ExecBatch`, `Prepare`/`Stmt`, `StructScan`/`StructAll`/`StructOne` |
| `pg/ mysql/ sqlite/ oracle/` | dialect-bound shortcuts (`Default`, `V11` for Oracle) |
| `catalog/constructs.json` | inventory of constructs + `implemented`/`planned` status per dialect | 
| `catalog/functions/*.json` | harvested function snapshots per dialect (see `catalog/SOURCES.md`) |
| `internal/catalog/` | shared loader/validator/progress report for `catalog/constructs.json` + function snapshots |
| `gen/` | public `squill/gen` codegen package: schema model, `squill-schema/1`/`squill-harvest/1` decoders, DDL parser, naming/type mapping, generator, `Introspect`/`Run` (driver linked by the caller) |
| `internal/fakedriver/` | stdlib-only `database/sql` driver for codegen L0 tests |
| `scripts/livecheck.ps1` | L3 driver-parity harness: throwaway module + real driver, never committed |
| `internal/sqlcorpus/` + `cmd/sqlcorpus/` | internal reference-corpus builder: harvests the PostgreSQL/SQLite/MySQL regression suites, normalizes + shape-dedupes statements, writes `testdata/sql/reference/` (gitignored) with `gap-report.md`/`reference.md`; never shipped |
| `internal/conformance/` + `cmd/conformance/` | driver-free real-engine conformance (W3): renders semantic cases to scripts, CI executes them with `psql`/`mysql`/`sqlite3` and diffs `testdata/conformance/*.expected`; no driver in the main module |
| `catalog/codegen/*.json` | SQL -> Go type maps per dialect (validated by `cmd/catalog`, consumed by `gen`/`cmd/squill-gen`) |
| `cmd/squill-gen/` | codegen CLI: `-json` (0.3.0), `-ddl` (0.3.1 PostgreSQL, 0.3.6 all dialects), `-rows` (0.3.2), `harvest` (0.3.3 PostgreSQL, 0.3.5 all dialects), `-dsn` (0.3.4) - see [`docs/codegen.md`](docs/codegen.md) |
| `cmd/catalog/` | CLI: validates the catalog and prints the progress summary (CI step) |
| `internal/site/` (+ `templates/`) | builds the Pages site (`index.html`, `catalog.html`, `functions.html`, `examples.html`, `.nojekyll`) from `features.go`, `func_matrix.go`, catalog data, `coverage.out` and the repository's `*_test.go` files (kept internal, not importable outside the module) |
| `cmd/site/` | thin CLI wrapper around `internal/site.Run` (`go run ./cmd/site -out _site`) |
| `docs/release-notes/` | one `<tag>.md` per release, byte-identical to the published GitHub release body; `TEMPLATE.md` holds the rules (no version heading, one line per change, `**Diff**` link, upgrade notes) |
| `docs/handoff-<scope>.md` | candidate specs, content-named (e.g. `handoff-port-feedback.md`, `handoff-scoped-fields.md`, `handoff-literal-sql.md`); the planned release lives in the status line and the roadmap row, so a scope can move between numbers without renaming. `handoff-0.4.0.md` stays the released `0.4.0` kickoff |

## Playbooks

### Change / add a feature flag
1. Add `FeatureX` const and an `AllFeatures` entry in `features.go`.
2. Add a cell for **every** dialect in `featureSupport`
   (`SupportNative`, `SupportEmulated`, `SupportNone`). Completeness is enforced
   by `TestFeatureSupportMatrixComplete`.
3. In the node: native branch via `c.d.Supports(FeatureX)`; otherwise emulate or
   `c.unsupported(FeatureX)`.
4. Add a case in `TestSupportLevelsMatchBehavior` with native + emulated
   expectations; behavior is checked for every dialect.
5. Regenerate the support matrix in `docs/dialect-support.md`:
   `SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync .`
   (PowerShell: `$env:SQUILL_UPDATE_DOCS='1'; go test -run TestREADMESupportMatrixInSync .; Remove-Item Env:SQUILL_UPDATE_DOCS`)
6. Update `docs/reference.md`; the Pages dialect matrix is generated from
   `features.go` automatically (no HTML edits).

### Port or fix a statement from the internal corpus
`docs/sql-corpus.md` is our own corpus: one tagged statement per row (`P*`
PostgreSQL, `M*` MySQL, `S*` SQLite, `O*` Oracle), the node that builds it, and a
status. Its **§Open items** is the reference for "what is actually missing":

- **corrected** — shapes a row used to call `fragment`/`raw` that render today
  (recursive `depth + 1`, data-modifying CTE, `($1 || ' days')::interval`,
  SQLite `datetime()`). Each is pinned by a test in `corpus_render_test.go`;
  never restore them to `Raw`, and change test + row together if a render moves.
- **still missing** — the one construct with no node (`expr.any_array_param`,
  a bound `= ANY($1)`); see `catalog/constructs.json` for the rest.
- **deliberate traps** — double-bound placeholders, inlined `LIMIT`/`OFFSET`,
  `Raw` refusing `$n`, verbatim `Raw` strings. Documented decisions, not bugs.
- **no spec yet** — shapes where squill has no policy (value-built intervals
  across dialects, typed SQLite `datetime()` helpers, data-modifying CTE
  portability). Ask before inventing one; the decision goes in that section
  first, with a render test.

`testdata/sql/corpus/*.sql` holds the statements themselves (LF, one tag per
block, `go test . -run TestCorpus` keeps them and the doc in step).

### Harvest the engine corpora (optional tooling, not our corpus)
`go run ./cmd/sqlcorpus` writes a gitignored local corpus from the PostgreSQL,
SQLite and MySQL regression suites, plus `gap-report.md` (which constructs the
engines exercise, ranked) and `reference.md` (engine-tested statements per
construct). Use it to *pick* work or to see real syntax; it is not evidence that
our corpus row is right. Never commit its output (MySQL is GPL-2.0).

### Add or complete a construct (progress tracking)
1. Flip its `"status"` to `"implemented"` in `catalog/constructs.json` only
   after the node + tests exist.
2. Commit `catalog/constructs.json` (and any harvested
   `catalog/functions/*.json` snapshot — see `catalog/SOURCES.md`). That is all:
   the Pages workflow rebuilds the landing page + catalog dashboard automatically
   on every push to `main`.
3. CI runs `go run ./cmd/catalog`, which validates the catalog and prints the
   progress summary. No generated HTML is committed or hand-edited.
4. Optional local preview: `go test ./... -count=1 -coverprofile=coverage.out`
   then `go run ./cmd/site -out _site -coverage coverage.out`, open
   `_site/index.html`.

### Add a dialect
Follow [`docs/adding-a-dialect.md`](docs/adding-a-dialect.md). Short version:
new `dialectID` + full `featureSupport` row + `quote`/`placeholder`/`paginate` +
`BuiltinDialects()` + subpackage + pagination tests + docs.

### Add a statement / expression node
Follow [`docs/adding-a-node.md`](docs/adding-a-node.md) and copy
[`docs/templates/`](docs/templates/). Short version: new file in root package,
struct + `DB` factory + `ToSQL` (`render(b.db.d, b)`) + `writeSQL(c *ctx)`,
tests across dialects, update `docs/reference.md`.

## Definition of done

- `gofmt -l .` prints nothing
- `go vet ./...`
- `go test ./... -count=1`
- `go run ./cmd/catalog` (catalog validates; Pages output is built automatically in CI)
- Support-matrix sync test passes (`docs/dialect-support.md`, regenerated if needed)
- `docs/reference.md` updated for public API changes
- No new dependency in core (or `exec`)

## Do not

- No ORM features (relations, lazy loading, identity map, sessions).
- No transaction control nodes (`BEGIN`/`COMMIT` SQL strings) in core.
- No dialect-name checks inside nodes; no `fmt.Sprintf` SQL.
- No emulation that needs an extra round-trip or changes semantics silently.
- No new third-party dependency without explicit approval.

## Commands

```powershell
gofmt -l . ; go vet ./... ; go test ./... -count=1
go test ./... -cover
go run ./cmd/catalog            # validate catalog + print progress summary
go run ./cmd/sqlcorpus          # local engine corpus + gap/reference reports (gitignored)
go run ./cmd/conformance -out _conformance   # render the W3 conformance scripts (CI executes them)
# local Pages preview (needs a coverage profile):
go test ./... -count=1 -coverprofile=coverage.out
go run ./cmd/site -out _site -coverage coverage.out
$env:SQUILL_UPDATE_DOCS='1'; go test -run TestREADMESupportMatrixInSync .; Remove-Item Env:SQUILL_UPDATE_DOCS   # regenerates docs/dialect-support.md
```
