# Raw SQL corpus

Raw statements harvested from the two production services that evaluated squill
(`apimicro-testing-worker`, `apimicro-testing-hub`), reduced to the constructs
that actually stress the builder. Two uses:

1. **Training / review** — each entry states what squill can express today and
   what it cannot, so a port does not rediscover it.
2. **Future parser input** — `0.6.0`'s SQL-first import parses this corpus
   (`testdata/sql/corpus/*.sql`) and must re-render it for the same dialect
   before it is allowed to claim support.

Adding a construct: follow
[`testdata/sql/corpus/README.md`](../testdata/sql/corpus/README.md) — next free
tag, one statement per tag, a matching row below, then
`go test . -run TestCorpus` (the corpus and this file are checked against each
other in both directions).

Status legend:

| Status | Meaning |
|---|---|
| `typed` | fully expressible, no raw SQL in the statement. Composing existing nodes (`Func`, `Op`, `Cast`, arithmetic) counts - only `Raw`/`RawValue`/`RawSQL` break it |
| `fragment` | the statement is built; one leaf needs `squill.Raw` |
| `raw` | no node for the construct; pass through `db.RawSQL` and keep the text |

**`typed` does not promise `bound`.** A typed row states that no SQL text was
hand-written; a value in it may still be a literal. The two axes are separate,
and reading `typed` as "parameterised" is the most common misreading of this
file:

| Axis | Question | Where it is answered |
|---|---|---|
| typed | did I have to write SQL text? | the Status column |
| bound | can the driver see this as a parameter? | [Binding: literal vs bound](#binding-literal-vs-bound) |

Rows marked `typed` that were once `fragment`/`raw` are pinned by a render test
in `corpus_render_test.go` - see [Open items](#open-items).

## PostgreSQL

| # | Construct | Status | Notes |
|---|---|---|---|
| P1 | `DISTINCT ON (x) … ORDER BY x, y DESC` | `typed` | `.DistinctOn(x)` + matching `OrderBy` |
| P2 | `COUNT(*) FILTER (WHERE c)` | `typed` | `CountStar().Filter(c)`; native PG, `CASE WHEN` emulation on MySQL/Oracle |
| P3 | `COUNT(DISTINCT x)` | `typed` | `CountDistinct(x)` |
| P4 | `EXTRACT(EPOCH FROM (a - b))` | `typed` | `Extract(ExtractEpoch, Op(a, "-", b))`; a value-built interval is `Cast[time.Time](Op(v, "\|\|", " days"), "interval")`, a code-level one is `SubInterval` |
| P5 | `(array_agg(x ORDER BY y))[1]` | `typed` | `Index(ArrayAgg(x).OrderBy(y), 1)` |
| P6 | `jsonb ->> 'k'`, `json_agg(json_build_object(...) ORDER BY ...)` | `typed` | `Op(f, "->>", "k")`; `JSONAgg(...)` with `OrderBy` |
| P7 | `FROM jsonb_array_elements_text(col) AS name` + select that column | `typed` | `As(Func[string](...), "name")` in `From`, then `squill.C("name")` for the column |
| P8 | `WITH RECURSIVE t AS (anchor UNION ALL step)` | `typed` | `WithRecursive` + `DB.UnionAll`; the `depth + 1` leaf is `Add(field, Val(1))` (`TestCorpusPostgresRecursiveDepthLeaf`) |
| P9 | `INSERT … ON CONFLICT (c) DO UPDATE SET … WHERE …` | `typed` | upsert builder incl. the predicate |
| P10 | `SELECT … FOR UPDATE SKIP LOCKED` | `typed` | `.ForUpdate().SkipLocked()` |
| P11 | `($1 = '' OR col ILIKE '%' \|\| $1 \|\| '%')` optional filter | `typed` | `Or(col.Eq(""), col.ILike(...))` — binds the value twice, which is fine |
| P12 | data-modifying CTE: `WITH x AS (UPDATE … RETURNING …) INSERT …` | `typed` | `DB.With("x", db.Update(...).Returning(...))` — `With` takes any statement (`TestCorpusPostgresDataModifyingCTE`) |

## Oracle

| # | Construct | Status | Notes |
|---|---|---|---|
| O1 | `MERGE INTO t USING (SELECT :1 … FROM dual)` | `typed` | upsert builder on the Oracle dialect |
| O2 | 11g `ROWNUM` pagination | `typed` | `.Limit(n).Offset(m)` on `oracle.V11` |
| O3 | 12c `OFFSET … FETCH NEXT …` | `typed` | same calls on `oracle.Default` |
| O4 | `TO_DATE(?, 'DD/MM/YYYY')` | `typed` | `Func[time.Time]("TO_DATE", v, "DD/MM/YYYY")` |
| O5 | `FETCH FIRST n ROWS WITH TIES` | `typed` | `.Limit(n).WithTies()` |

## MySQL

| # | Construct | Status | Notes |
|---|---|---|---|
| M1 | `LIMIT 20 OFFSET 40` | `typed` | `.Limit(20).Offset(40)`; both inlined |
| M2 | `LIMIT 18446744073709551615 OFFSET n` (offset only) | `typed` | `.Offset(n)` alone; the paginator emits MySQL's documented no-limit idiom |
| M3 | `ON DUPLICATE KEY UPDATE col = new_row.col` (8.0.19+) | `typed` | `.OnConflict(...).DoUpdate(...)` renders `AS new_row` |
| M4 | `NOW() - INTERVAL 35 MINUTE` | `typed` | `mysql.Ago(...)` / `SubInterval`; unquoted, inlined, infix |
| M5 | `UPDATE a JOIN b ON … SET a.col = ?` | `typed` | `.Join(...)` + qualified `Set("a.col", v)`; unqualified hits 1052 |
| M6 | `COUNT(*) FILTER` emulated as `SUM(CASE WHEN …)` | `typed` | `CountStar().Filter(c)` |
| M7 | `INSERT IGNORE` | `typed` | `.Ignore()` |
| M8 | `col ->> '$.k'` + `GROUP_CONCAT(… ORDER BY … SEPARATOR …)` | `typed` | `mysql.JSONExtract` / `StringAgg(...).OrderBy(...)` |
| M9 | `FOR UPDATE SKIP LOCKED` (8.0+) | `typed` | `.ForUpdate().SkipLocked()` |

## SQLite

| # | Construct | Status | Notes |
|---|---|---|---|
| S1 | `LIMIT 20 OFFSET 40` | `typed` | `.Limit(20).Offset(40)` |
| S2 | `ON CONFLICT (c) DO NOTHING` | `typed` | `.OnConflict(c).DoNothing()` |
| S3 | `INSERT OR IGNORE` | `typed` | `.Ignore()` |
| S4 | `datetime('now', '-35 minutes')` | `typed` | no typed node: `Func[time.Time]("datetime", "now", "-35 minutes")` binds both strings (`TestCorpusSQLiteDatetimeModifier`). SQLite has no interval type; `SubInterval` fails closed here |
| S5 | `json_extract(col, '$.k')` | `typed` | `Func[string]("json_extract", col, "$.k")`; the path is a bound argument |
| S6 | `… WITHOUT ROWID` | `typed` | `CreateTable(...).WithoutRowID()` (DDL) |
| S7 | `… STRICT` | `typed` | `CreateTable(...).Strict()` (DDL); one option per statement, squill rejects a comma list |

## Engine regression corpora (local only)

The second corpus is harvested, not written by hand: `cmd/sqlcorpus`
(`internal/sqlcorpus`) pulls the engines' own regression suites and turns them
into statements the builder must eventually be able to express.

| Source | Suite | Files | Why |
|---|---|---|---|
| PostgreSQL `src/test/regress/sql` | `postgresql-regress` | 39 | JOINs, window frames, `DISTINCT ON`, `ON CONFLICT`, `RETURNING`, grouping sets, arrays, JSON |
| SQLite `test/*.test` | `sqlite-test` | 48 | TCL-embedded SQL: edge-case syntax, `WITH RECURSIVE`, window functions, `RETURNING`, row values, upsert |
| MySQL `mysql-test/t/*.test` | `mysql-test` | 30 | mysqltest DSL: multi-table `UPDATE`/`DELETE`, `ON DUPLICATE KEY`, `WINDOW` clauses, `WITH ROLLUP` |

```powershell
go run ./cmd/sqlcorpus                     # fetch/cache + build everything
go run ./cmd/sqlcorpus -dialect sqlite     # one engine
go run ./cmd/sqlcorpus -src D:\src\postgres  # use a local clone, no network
go run ./cmd/sqlcorpus -list               # print the registry
```

Output goes to `testdata/sql/reference/` and is **gitignored on purpose**:

- `manifest.json` - per upstream file: provenance, SHA-256, statement counts,
  licence;
- `<dialect>/<suite>__<file>.sql` - the normalized statements, one per entry;
- `gap-report.md` - the constructs the engines exercise, with the `planned` ones
  ranked by frequency;
- `reference.md` - one engine-tested statement per construct and dialect.

Each suite needs a different pre-pass, which is the whole reason the extractor
exists: psql scripts need `\command` lines and `COPY ... stdin` payloads removed,
SQLite tests are TCL (SQL lives in brace blocks, nested several deep), and
mysqltest has its own directives and a `delimiter` that can change mid-file
(`delimiter //;` ... `delimiter ;//`). Statements are then split with the
engine's own quoting rules (dollar quotes, `E''`, backticks, `[ident]`,
`#` comments), whitespace-normalized, and deduped by shape (literals replaced by
placeholders) per dialect.

Nothing in the corpus is rendered by squill: it answers "which constructs are
real and how often do engines use them", and it is the reference to write a node
against. It is also the input the `0.6.0` SQL-first import will have to
re-render. The MySQL suite is GPL-2.0, which is why the output stays local and
only the extractor (our code) is committed.

### Using the corpus

The reports are the working surface; the `*.sql` files are the raw material.

| Question | Where |
|---|---|
| What should I build next? | `gap-report.md` -> "Backlog the corpus proves is worth building" (planned constructs with real engine evidence) |
| How often do engines use X? | `gap-report.md` -> "Implemented constructs the corpus exercises" (frequency-ordered) |
| Which implemented nodes have no engine statement yet? | `gap-report.md` -> "Implemented constructs the corpus never touches" |
| What SQL does construct X look like? | `reference.md` -> `### \`<construct-id>\`` (status, node, up to 3 statements per dialect) |
| Where did a statement come from, and may I commit it? | `manifest.json` -> `source`, `sha256`, `license` per file |
| What syntax did the extractor not classify? | `gap-report.md` -> "Unclassified statements" (add a detector row in `internal/sqlcorpus/detect.go`) |

Lookups are plain text, so no index is needed:

```powershell
# one construct, with its statements
Select-String -Path testdata/sql/reference/reference.md -Pattern '^### `insert\.on_conflict`' -Context 0,30
# which files contain a SQL shape
Select-String -Path testdata/sql/reference/*/*.sql -Pattern 'FILTER \(WHERE' -List
```

Rules for readers (human or agent):

- the corpus is evidence, not a spec - a statement proves the engine accepts
  that syntax, not that squill must reproduce it verbatim;
- it is read-only: regenerate with `go run ./cmd/sqlcorpus`, never hand-edit;
- never commit it, and never paste long passages into committed docs or release
  notes (the suites are third-party, MySQL is GPL-2.0);
- samples in `reference.md` are capped at three per dialect, one line each; the
  full statement is in the `<dialect>/` corpus files;
- the sources are *test* suites, so they contain deliberate errors, `EXPLAIN`s,
  catalog probes and harness leftovers - if a sample looks invalid, suspect the
  statement before the extractor.

Status legend lives above; the open questions and the corrections are in
[Open items](#open-items), and `AGENTS.md` points here before any port or fix.

## Binding: literal vs bound

Every value position in the builder falls into one of two groups. The first is
bound (the driver sees a parameter); the second is a **literal by design**, and a
`typed` row that uses one is still typed - it is just not parameterised.

| Inlined position | API | Why it is not a bind |
|---|---|---|
| `LIMIT` / `OFFSET` / `FETCH FIRST n` | `.Limit(n)` / `.Offset(n)` / `.WithTies()` (`uint64`) | type-safe as a `uint64`; Oracle 12.1 has bind quirks with `OFFSET`/`FETCH`, and the page number never varies within one statement |
| interval counts | `IntervalValue(n, unit)`, `pg.Ago`, `oracle.Ago`, `SubInterval` | the unit must be syntax, and the count is a `uint64`; MySQL's `INTERVAL n UNIT` cannot be a value expression at all |
| SQLite date modifiers | `sqlite.Ago` | `datetime('now', '-35 minutes')` takes a *string modifier*; a bind is legal but the unit text still has to come from code |
| Oracle format model | `oracle.ToDate(v, fmt)` | the model decides the parse, not the data; inlining it keeps the statement text stable and the allowlist makes it safe |
| window frame bounds | `Preceding(n)`, `Following(n)`, `RowsBetween(...)`, `Ntile(n)` | frame bounds are clause syntax |
| sequence DDL options | `Start`, `Increment`, `Min`, `Max`, `Cache` | DDL, not a statement value |

Everything else is bound: `Where`/`Having` values, `Values`, `Set`, `In`, `Func`
arguments, `Raw`'s `?`, `pg.AnyOf`'s whole slice.

Consequences worth knowing:

- **Statement text varies with the inlined value.** A page-size or window of 20 vs
  21 is two distinct SQL strings, so a statement cache or plan cache sees two
  entries. That is the price of the guarantees above.
- **A "bind everything" audit will flag these rows.** It is measuring the bound
  axis while the row answered the typed axis. Both statements are true.
- **The fail-closed direction still holds:** an inlined value is never
  interpolated user input. Counts are `uint64`, units and format models are
  code constants checked against an allowlist, and anything outside it errors at
  render.

## Behaviour that is not a gap

| Behaviour | Why it looks like a bug |
|---|---|
| A reused placeholder binds twice | `Raw("(? = '' OR col = ?)", v, v)` renders `$1`/`$2`; PG accepts the extra parameter. Count `?` consumed, not distinct placeholders. |
| `Raw` rejects PG-native `$1` when args are given | squill numbers placeholders itself; `Raw` takes `?`. Using `$n` as a literal only works with no args, and then it is wrong on every other dialect. |
| `LIMIT`/`OFFSET` are inlined, not bound | deliberate: `uint64` is type-safe and avoids Oracle 12.1 bind quirks |
| `Raw` with a string argument renders it verbatim | that is the escape hatch; use `Field`/`C`/`Func` when identifiers must be quoted per dialect |

## Open items

The state of this corpus as code, for anyone porting a statement or changing a
node. Read it first: four rows were mislabelled, one construct has no node, four
behaviours are deliberate, and four questions have no spec yet.

### Corrected: the claim was wrong, the shape is supported

| Tag | Was | Now | Pinned by |
|---|---|---|---|
| P4 | `fragment` (corpus comment) | `typed` | `TestCorpusPostgresDynamicInterval`, `TestCorpusPostgresIntervalArithmetic` |
| P8 | `fragment` | `typed` | `TestCorpusPostgresRecursiveDepthLeaf` |
| P12 | `raw` ("no node") | `typed` | `TestCorpusPostgresDataModifyingCTE` |
| S4 | `raw` ("the one real SQLite gap") | `typed` | `TestCorpusSQLiteDatetimeModifier` |

Do not restore these to `Raw`: `DB.With` accepts any statement, arithmetic is
`Add`/`Sub`, an interval built from a value is `Cast(Op(v, "||", " days"),
"interval")`, and SQLite modifiers are ordinary string arguments to `Func`. If a
render changes, the test and the row change in the same commit.

### Still missing: no node

| Construct | Tracked as | Workaround today |
|---|---|---|
| ~~`col = ANY($1)` - a *bound* array parameter~~ | `expr.any_array_param` (`implemented` since `pg.AnyOf`) | closed: `pg.AnyOf(col, vals)` renders `("col" = ANY($1))` with one array bind. Driver caveat: pgx encodes `[]T` natively, `lib/pq` needs `pq.Array`, and a JSON transport that flattens params cannot express it - use `Field.In(...)` there |

### Typed but odd: correct, and deliberately not hidden

Rows marked `typed` render real SQL with no raw fragment. Three of them still
read oddly at the call site, and that is recorded here rather than smoothed over
in the Notes column, because "it works" and "it reads well" are different claims:

| Tag | Call site | Why it reads odd | Verdict |
|---|---|---|---|
| M2 | `.Offset(n)` alone | renders MySQL's no-limit idiom `LIMIT 18446744073709551615 OFFSET n`; the max-uint sentinel looks like a bug in a log | keep: the alternative is a full-table-free `LIMIT` that MySQL does not have |
| P11 | `Or(col.Eq(""), col.ILike(p))` | binds the same value twice (`$1`, `$2`) | keep until a bind-once node exists; the SQL is correct and PG accepts the extra parameter |
| P4 | `Cast(Op(v, "\|\|", " days"), "interval")` | builds an interval by concatenating a value with a unit string | candidate for an enhancement; needs a spec for MySQL, which cannot bind an interval count |

### Deliberate traps: not bugs, do not "fix"

The four rows in [Behaviour that is not a gap](#behaviour-that-is-not-a-gap):
double-bound placeholders, `Raw` refusing `$n`, inlined pagination numbers,
verbatim `Raw` strings. Each one is a documented decision, and "fixing" it would
change rendered SQL that callers already depend on.

### No spec yet: ask before inventing one

| Question | Today | What a decision has to cover |
|---|---|---|
| Should a value-built interval get a node? | `Cast(Op(v, "||", " days"), "interval")` works, but it is PostgreSQL-specific and reads poorly | MySQL inlines interval counts (`INTERVAL 35 MINUTE`), Oracle would need `NUMTODSINTERVAL`; a node needs all three or an explicit unsupported entry |
| Typed helpers for SQLite `datetime()` modifiers | generic `Func[time.Time]("datetime", ...)` only | `SubInterval` deliberately fails closed on SQLite; a wrapper would need a modifier allowlist (units, signs) to stay deterministic |
| Is `Func`/`Op`/`Cast` composition `typed`? | yes — the status legend says so | it defines what "fully expressible" means for every future row; keep it aligned with `docs/reference.md` |
| Should data-modifying CTEs be documented as PostgreSQL-only? | they render on PostgreSQL; MySQL and Oracle have no equivalent | either a capability note here or a `features.go` entry; today nothing tells a caller it will not port |

When one of these is settled, record it in this section, add the render test,
and only then change the row status.
