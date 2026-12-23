# Handoff to `0.4.0` — pre-1.0 API hardening + conformance

Operative kickoff document for the agent/person taking `0.4.0`. It consolidates
the roadmap design ([`roadmap.md`](roadmap.md) §Handoff to `0.4.0`), the deferred
audit backlog ([`audit-0.3.7.md`](audit-0.3.7.md)), and the mechanics that
actually shipped `0.3.x`. Read [`AGENTS.md`](../AGENTS.md) first; this document
does not relax any rule there.

## 1. Where the repository is

| Item | State |
|---|---|
| Latest release | `v0.4.2` (tag + GitHub Release, body byte-identical); all `v0.3.0`-`v0.4.2` published |
| In progress | `0.4.3` scope landed on `main` - dialect helper ownership, checked column metadata, typed DML assignments, typed output aliases (`AsOutput[T]`/`Output[T]`) and the function matrix (including `Least`/`DateTrunc` and dialect-only rows); release notes/tag pending explicit approval. `0.4.4` (single-source row mapping) and the security-gated `0.4.5` (literal SQL) follow. `0.4.0`-`0.4.2` released |
| `0.3.x` codegen | complete: `-json`, `-ddl` (5 dialects), `-rows`, `harvest` (5 dialects), `-dsn`, public `squill/gen` |
| Construct catalog | 230/230 implemented (100%) - the last planned row closed via `pg.AnyOf` |
| Dependencies | **zero** in the main module (core, `exec`, `gen`); driver-based code lives outside it |
| Coverage (Pages) | overall 86.0%; squill 89.3, exec 87.4, gen 85.4, cmd/catalog 97.6, cmd/squill-gen 85.1, internal/catalog 86.4, internal/site 87.6 |
| Feature matrix | 111 features × 5 dialects, computed from `features.go` |
| `go.mod` | `go 1.27`, no requirements |

Live verification done in `0.3.x`: PostgreSQL 16.16, MySQL 8.4.13, sqlite3,
Oracle 26ai Free and Oracle 11g XE harvest; `pgx` vs `lib/pq` byte-identical
generated output. Details in [`codegen.md`](codegen.md) and
[`audit-0.3.7.md`](audit-0.3.7.md).

## 2. Mission and boundaries

`0.4.0` is **additive**: no public signature changes. The `0.3.x` line already
shipped its breaking-window decision by *not* taking one — the `...Expr`
tightening of the condition methods is **not scheduled** (see §4 W2). Scope:

1. **Parameter budget + chunking** (`Dialect.MaxParams`/`MaxInList`,
   `InsertBuilder.Chunked`, `InChunked`) — all additive.
2. **Real-engine conformance** with no dependency: generated scripts executed by
   each engine's own client in CI, tiered by workflow.
3. **Remaining audit fixes** (performance/security items listed in
   [`audit-0.3.7.md`](audit-0.3.7.md) §Deferred). The two `exec` items
   (`StructScan`/`StructAll` plan caching, `StmtCache` lock scope) are the
   **`0.3.9`** slice; audit batch 2 and the CI items are the **`0.3.10`** slice.
4. **Docs/coverage finish**: migration guide, reference updates, coverage floors,
   README matrix regeneration.

Non-goals (do not absorb):

- Renaming `DB` — add `DB.Supports(f Feature) bool` if wanted (patch-sized).
- `DB.Interpolate` — explicitly deferred, not planned for `0.4.0`.
- Migrations (`0.5.x`), SQL parsing/advisor (`0.6.0`), more dialects (`0.7.0`).
- **Any change to an existing signature.** `Where(...Expr)` and friends are off
  the table for `0.4.0`; a port that follows
  [`migrating-from-go-sqlbuilder.md`](migrating-from-go-sqlbuilder.md) must not
  need a second pass.
- Any third-party dependency in the main module. Drivers are not used at all:
  the conformance suite runs each engine's own client, and the driver-based
  codegen checks live in `scripts/livecheck.ps1` outside the module.

## 3. Hard rules (violating these fails review)

- Dialect behavior is data: `features.go` cells via `c.d.Supports(f)`; never
  `if d.Name() == "mysql"`. Every new dialect-specific behavior needs a cell in
  **all five** dialect rows (`TestFeatureSupportMatrixComplete`).
- Values are always bound; identifiers come from `Table`/`Field`; `Raw`/`RawSQL`
  text is constants only. No `fmt.Sprintf` SQL.
- Emulate only when deterministic; otherwise `c.unsupported(FeatureX)`.
- One render pass; subqueries/CTEs are nodes. Pagination uses `writePaginated`.
- `gofmt -l .` empty, `go vet ./...` clean, `go test ./...` green,
  `go run ./cmd/catalog` green, README matrix regenerated
  (`SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync .`).
- No tags, releases or public API changes without explicit approval.
- Update `docs/reference.md` for public surface changes and
  `docs/security.md` for any new literal/raw sink.

## 4. Workstreams

### W1 — Parameter budget and chunking (additive API, one behaviour change)

**Landed on `main`.** Design is fixed in [`roadmap.md`](roadmap.md): an
**optional** dialect interface so external `NewDialect` implementations keep
compiling.

```go
// dialect.go (new optional interface; same pattern as tiesPaginator)
type paramBudget interface {
    maxParams() int // 0 = no cap
    maxInList() int // 0 = no cap
}
```

Reference values: PostgreSQL 65,535 binds; MySQL 65,535; SQLite 32,766
(999 before 3.32); Oracle 65,535 binds but **1,000 expressions per `IN` list**.

Decision actually shipped: the budget is **not** a `features.go` cell — it is
server behaviour, not query syntax, so no rendering path branches on it. The
enforcement points are `render()` (statement-wide count, checked after rendering
because only then is the argument count final) and `inExpr.writeSQL` (per-list
count). Both fail closed with the limit, the actual count and the remedy; a
custom dialect without `paramBudget` is uncapped.

| Piece | Where | Behaviour |
|---|---|---|
| `paramBudget` + caps | `dialect.go` | PG/MySQL 65535, SQLite 32766, Oracle 65535 + 1000 |
| Statement budget | `context.go` `render` | over budget -> error naming limit, count, `Chunked`/`InChunked` |
| `In`/`NotIn` list budget | `expr.go` `inExpr` | over the list cap -> error naming the cap and `InChunked` |
| `Value.InChunked` | `value.go` + `inChunkedExpr` | splits at the list cap, `OR`ed and parenthesised; refuses > 8 lists (Oracle SQL text is 64 KB) |
| `InsertBuilder.Chunked` | `dml.go` | `[]Statement` sharing the column list; derives the size from the budget when `<= 0`; refuses `RETURNING`/`WITH`/`FromSelect`/`DefaultValues` and over-budget explicit chunks |
| `exec.ExecBatch` | `exec/batch.go` | documented as "does not split" |

Decided: a chunked `INSERT ... RETURNING` is **unsupported** — each chunk would
report only its own rows, which reads like a complete result but is not; the
error says to render and execute each chunk. Upsert/Ignore/Replace remain
allowed per chunk, with the documentation stating that a conflict spanning
chunks is no longer a single-statement error and that atomicity needs a
transaction. Tests live in `budget_test.go`; the fail-closed rule is recorded in
[`security.md`](security.md) §9 and the API in [`reference.md`](reference.md).

### W2 — Typed conditions (`...Expr`) — **not scheduled**

Decision: `0.4.0` ships no signature change. Tightening the condition methods
(`Where`/`Having`/`Update.Where`/`Delete.Where`/`Insert.Where`) to `...Expr`
was the planned `0.4.0` break and is now deferred, not dropped from the
backlog. Keep it documented so it is a deliberate future decision:

- Applies to `Where`/`Having`/DML `Where` (they already funnel through `toExpr`
  in `expr.go`), and would have to extend to `And`/`Or`/`Not`, which accept
  raw strings today and would otherwise keep the hole open.
- `Select`/`From`/`GroupBy`/`OrderBy` stay `...any` (SQL-first ergonomics), as
  do the DML `Using`/`From` table lists.
- Cost when it happens: `Where(conds...)` over `[]any` stops compiling (use
  `[]squill.Expr`); `Where("deleted_at IS NULL")` becomes
  `Where(squill.Raw("deleted_at IS NULL"))`.
- Until then, [`migrating-from-go-sqlbuilder.md`](migrating-from-go-sqlbuilder.md)
  §2 is the guidance: pass `Expr` values anyway, so a later tightening is a
  no-op for call sites that followed it.
- Migration guide itself ships in `0.3.10` and is **not** tied to this item.

### W3 — Real-engine conformance (driver-free, **landed**)

**Decision (approved):** no dependency and no nested module. The suite lives in
`internal/conformance` + `cmd/conformance`, renders self-evaluating SQL scripts,
and CI executes them with each engine's own client. `go.mod` gains nothing, so
the zero-dependency promise stays intact and the "driver approval" gate is
moot.

- `internal/conformance/conformance.go` renders a script per engine: fixtures
  (squill DDL/DML, bind values inlined by test-only quoting) followed by, for
  each case, `FAIL:<case>` (when the mismatch query returns rows) and
  `ok:<case>` (when it does not). `testdata/conformance/<engine>.expected` is
  the committed marker list, so adding or removing a case is visible in review.
- `cmd/conformance -out _conformance` writes the scripts (gitignored);
  `.github/workflows/conformance.yml` runs PostgreSQL 16, MySQL 8.4 and SQLite
  on every PR/push and diffs the printed markers against the committed lists.
- Cases assert rows and semantics, not SQL text: `like_escape` (ESCAPE makes
  `%`/`_` from data literal), `ilike_ascii` (`ILIKE` native vs
  `LOWER() LIKE LOWER()`), `nulls_last_asc`/`_desc` (emulated ordering, per
  position), `offset_only` (MySQL `LIMIT 18446744073709551615 OFFSET n`,
  SQLite `-1`), `tuple_in` (row-value pairing, not id-only matching),
  `upsert_merge` (`ON CONFLICT` vs `ON DUPLICATE KEY UPDATE`, update-only
  semantics preserved).
- Verified live before landing: all seven markers pass on PostgreSQL 16,
  MySQL 8.4 and SQLite 3.x with the generated scripts.
- Oracle stays out of PR CI (its `slim` image is too heavy); `MERGE` semantics
  are recorded in the release notes and the codegen live workflow covers the
  Oracle client pipeline.
- `-race` is already in the unit suite, and the nightly fuzz workflow covers
  `FuzzRawPlaceholders`; neither changes with W3.
- Adding a *driver* later still needs explicit approval - but nothing in this
  plan does. New cases go in `internal/conformance/cases.go` plus a regenerated
  `*.expected` file.
- `.expected` files must stay LF (`.gitattributes`: `*.expected text eol=lf`);
  with `core.autocrlf=true` on Windows a CRLF checkout fails
  `TestCommittedExpectedMarkersMatch` with visually identical got/want.

### W4 — Remaining audit fixes (from `audit-0.3.7.md`)

The first two `exec` bullets are the **`0.3.9`** slice (`StructScan` plan
caching, `StmtCache` lock scope + bounding; see `CHANGELOG`). What remains
below still lands **before** the API work: it touches internals and keeps
`0.4.0` honest.

- `exec/scan.go`: cache column→field plan (struct type + column signature),
  reuse `dest []any`; `rows.Columns()` once per result set.
- `exec/stmt_cache.go`: don't hold the mutex across `PrepareContext`; per-key
  `sync.Once`/`sync.Map`; document/bound growth for paginated SQL.
- Core render micro-allocations: `ident`/`bind` interface assertions per call,
  `writePaginated` sub-buffer + `Sprintf` copies, two-level feature-map lookup,
  INSERT/VALUES capacity pre-pass.
- Benchmarks: add `Clone`, deep `And`/`Or`, CTE/window nesting to
  `bench_test.go`; alloc assertions or tracked baselines where stable.
- `internal/site`: memoize file→package in coverage parsing;
  `internal/catalog`: avoid materializing `[]json.RawMessage` only to count.
- CI: stop running the full suite twice on `push` to `main` (dedupe
  `ci.yml`/`pages.yml`); move `configure-pages` out of the job that runs tests so
  `pages: write` never coexists with repo code; shrink `PGPASSWORD` scope in
  `codegen-live.yml`.
- Coverage floors: **landed in `0.3.10`** (`coverage_floor_test.go`,
  `TestCoverageFloors` behind `SQUILL_COVERAGE_FLOOR=1`, wired into CI):
  overall and `squill`/`exec`/`gen`/`internal/*`/`cmd/squill-gen` at 85%,
  `cmd/catalog` at 90% (its tests landed with the floors). Wrappers are
  excluded by design. Overall is 86.0% as of `0.3.10`.

### W5 — Docs, release mechanics, coverage

- `docs/reference.md`: new interfaces/methods; migration notes.
- `docs/security.md`: parameter budgets fail closed; any new raw sink.
- `README`: regenerate matrix; update roadmap status per slice.
- Coverage card set lives in `internal/site/site.go` (`loadCoverage` curated
  list). `cmd/site` and `internal/fakedriver` are intentionally off the cards;
  they still count in the "all packages" total.
- Release notes: one file per tag under `docs/release-notes/<tag>.md`, LF, one
  trailing newline, no version heading, `**Diff**` link with commit count.

## 5. Suggested order of PRs

Audit batch 1 is the **`0.3.9`** slice (`exec.StructScan`/`StructAll` plan
caching, `StmtCache` lock scope + bounding). Audit batch 2 and the migration
guide are the **`0.3.10`** slice. The order below starts at batch 2 and never
contains a breaking change.

1. **Audit batch 2**: core render micro-allocations + benchmark gaps;
   site/catalog allocation fixes; `docs/migrating-from-go-sqlbuilder.md`.
   (No API change.) → `0.3.10`
2. **CI batch**: dedupe workflows, Pages token scoping, `-race` in unit CI,
   nightly fuzz. (No API change.)
3. ~~`cmd/catalog` tests + coverage floors~~ — landed in `0.3.10` (97.6%, floors in CI).
4. ~~**W1 parameter budget**~~ — landed on `main` (feature/no breaking
   semantics; chunking API is additive). See §4 W1 for the shipped decisions.
5. ~~**W3 conformance + workflow**~~ — landed driver-free: generated scripts,
   `psql`/`mysql`/`sqlite3` in CI, committed marker lists. See §4 W3.
6. **Docs/release prep**, then tag `v0.4.0` only with approval.

Each PR keeps the full DoD green. No PR on this list changes an existing
signature; W2 stays documented-but-unscheduled (§4).

## 6. Verification recipes

```powershell
gofmt -l .
go vet ./...
go test ./... -count=1
go run ./cmd/catalog
$env:SQUILL_UPDATE_DOCS='1'; go test -run TestREADMESupportMatrixInSync .; Remove-Item Env:SQUILL_UPDATE_DOCS
go test ./gen -run '^$' -fuzz FuzzParseDDL -fuzztime 10s
go test ./... -count=1 -race          # cheap subset acceptable
go run ./cmd/conformance -out _conformance   # then run the script with the engine's own client
```

Coverage: use an **absolute** profile path with the variable expanded by the
shell, e.g. `go test ./... -count=1 -coverprofile="C:\Temp\cov.out"`; a relative
`coverage.out` has silently failed to appear here, and `-coverprofile=$env:TEMP\cov.out`
reaches the tool as a literal `$env:TEMP\cov.out` in non-interactive shells
(quote it, or hardcode the absolute path). Site preview:

```powershell
go run ./cmd/site -out $env:TEMP\site -coverage $env:TEMP\cov.out
```

### Live engines (WSL docker)

WSL Alpine has docker; user containers `gw-pg-fresh` (5432), `gw-mysql-probe`,
`gw-ora11`, `gw-ora23` are theirs — do not remove them. For tests, start your own
on alternate ports:

- PostgreSQL 16: `-p 55432:5432`
- MySQL 8.4: `-p 53306:3306` (wait for `mysql -uroot -proot -e "SELECT 1"`, not
  just `mysqladmin ping`: the init-phase socket answers ping early). Harvest
  output needs `mysql -N -B -r` (`-r` = raw; otherwise tabs become `\t`).
- Oracle `slim`: only **one** Oracle container at a time on this host — a fourth
  Oracle-family container wedged WSL in `0.3.5`; recovery was
  `wsl --terminate Alpine` + manual `dockerd`. Avoid recreating that.
- Always clean up your containers; never remove `gw-*`.

## 7. Release / approval mechanics (learned in `0.3.x`)

- Commit slices on `main`; tag only after explicit approval.
- Tag: `git tag -a vX.Y.Z -m "..."`; push `main` and the tag.
- **Tags are not GitHub Releases.** After tagging, publish the release:
  ```powershell
  gh release create vX.Y.Z --verify-tag --title vX.Y.Z `
    --notes-file docs/release-notes/vX.Y.Z.md
  ```
  Use `--latest` for the newest and `--latest=false` when backfilling so the
  "Latest" badge lands where intended. Verify the body equals the file
  (`gh api repos/.../releases/tags/vX.Y.Z`), after newline normalization.
- Do not round-trip release notes through the PowerShell console /
  `Set-Content` with non-ASCII: it mangled `İ` once. Use
  `[IO.File]::ReadAllText/WriteAllText` with `UTF8Encoding($false)`.
- Verify the published body by **bytes**, not by piping `gh` into the console:
  `gh api ... | ConvertFrom-Json` (or `gh release view | Set-Content`) decodes
  stdout with the console codepage, so `…` comes back as `ÔÇª`/`.` and a correct
  release looks corrupted. Fetch the JSON with `curl.exe -o <file>`, parse it
  with `[IO.File]::ReadAllText`, and compare UTF-8 bytes against the notes file.
  A false "body differs" has already cost a debugging round.
- Never move a pushed tag for a docs typo; fix the file on `main` and note it.

## 8. Definition of done for `0.4.0`

- [x] W1: `paramBudget` (PG/MySQL 65,535, SQLite 32,766, Oracle 65,535 + 1,000
      per `IN` list), `InChunked`, `InsertBuilder.Chunked`, fail-closed errors,
      per-dialect tests (`budget_test.go`) + docs. Chunked `RETURNING` is
      unsupported by decision (see §4 W1).
- [x] **No signature changes**: the exported diff is additions only (checked
      with `git diff v0.3.11 -- '*.go'`); the migration guide holds with `0.3.x`
      code unchanged.
- [x] W3: driver-free conformance (`internal/conformance` + `cmd/conformance`),
      PR workflow on PostgreSQL 16 / MySQL 8.4 / SQLite, committed marker
      lists, all seven cases verified live before landing. No driver or nested
      module, so the approval gate was not needed.
- [x] W4: remaining audit fixes landed with tests/benchmarks; CI dedupe/token
      scoping verified in `ci.yml`/`pages.yml`/`codegen-live.yml`. (Audit
      batch 1 = `0.3.9`, batch 2 = `0.3.10`.)
- [x] Coverage: floors met in `0.3.10` (86.0% overall, `cmd/catalog` 97.6%), cards still generated.
- [ ] DoD: `gofmt`, `vet`, `test`, catalog, README matrix, `-race`, fuzz run.
- [x] `docs/reference.md`, `docs/security.md`, `README`, `CHANGELOG` updated;
      `docs/release-notes/v0.4.0.md` drafted (LF, no version heading, `**Diff**`
      link; re-check the commit count at tag time).
- [x] Tag `v0.4.0` + GitHub Release published (approved; body verified
      byte-identical, `--latest`).
- [x] `0.4.1` patch slice: `DB.Supports(f)` and the zero-value `ToSQL` guard
      (`renderWith`), with `zero_value_test.go`; the README code fence had
      already been fixed.

## 9. Traps already paid for (do not rediscover)

- `squill.NativeType` returns a `Type` **value**, not a Go type — it cannot be a
  `Field[T]` type argument; codegen uses generated `[]byte` aliases.
- SQLite `INTEGER PRIMARY KEY` reports `notnull=0`; harvest derives NOT NULL from
  `pk > 0`. Oracle hidden/virtual columns have `COLUMN_ID = NULL` (skip them).
- Oracle `EXISTS` PK probes are pathologically slow on 11g; use a join.
- MySQL batch output escapes tabs (`-r` needed). SQLite cannot `ORDER BY` a
  non-result column in a compound SELECT (order in an inner select).
- Codegen identifiers are generated Go, not SQL: review map/DDL/JSON as code;
  `db` tags are `strconv.Quote`d; writes are ownership-checked/atomic.
- Relative `-coverprofile`/`coverage.out` paths have silently not materialized
  here; use absolute temp paths.
- **`pg.AnyOf(col, vals)` binds a Go slice as one parameter.** Native drivers
  encode it (pgx yes; `lib/pq` needs `pq.Array`); a text interpolator or a JSON
  transport that flattens params cannot - go-sqlbuilder's `Interpolate` fails
  with `ErrInterpolateUnsupportedArgs: only byte slices are supported`. For
  those paths use `In(...)`/`InChunked(...)`, or keep a PostgreSQL array-literal
  string (`pgArray`) plus an explicit cast (`col = ANY($1::text[])`) over the
  params transport.
- **`InChunked` splits only the dialect's IN-list cap** (Oracle 1,000, eight
  lists max). PostgreSQL/MySQL/SQLite declare no IN-list cap, so `InChunked`
  renders the same single list as `In` and the statement-wide bind budget
  (65,535 / 32,766) still fails closed at `ToSQL` - a PostgreSQL `IN` over
  65,535 values needs statement batching or one array-literal bind, not
  `InChunked`. `InsertBuilder.Chunked` yields independent statements; they are
  atomic only inside a transaction, not across a transport that executes one
  statement per call.
- Conformance `.expected` files are compared byte-for-byte with `\n`-joined
  output. With Windows `core.autocrlf=true` a fresh checkout gets CRLF and
  `TestCommittedExpectedMarkersMatch` fails with got/want looking identical;
  `.gitattributes` pins `*.expected text eol=lf` (existing Windows clones need a
  re-checkout of those files).

## 10. Asking for approval

Stop and ask before: tagging/releasing, adding any dependency or nested module,
changing a public signature beyond the `0.4.0` plan, or altering the security
trust boundaries. Everything else in §5 can proceed without a round-trip.
