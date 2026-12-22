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
| `typed` | fully expressible, no raw SQL in the statement |
| `fragment` | the statement is built; one leaf needs `squill.Raw` |
| `raw` | no node for the construct; pass through `db.RawSQL` and keep the text |

## PostgreSQL

| # | Construct | Status | Notes |
|---|---|---|---|
| P1 | `DISTINCT ON (x) … ORDER BY x, y DESC` | `typed` | `.DistinctOn(x)` + matching `OrderBy` |
| P2 | `COUNT(*) FILTER (WHERE c)` | `typed` | `CountStar().Filter(c)`; native PG, `CASE WHEN` emulation on MySQL/Oracle |
| P3 | `COUNT(DISTINCT x)` | `typed` | `CountDistinct(x)` |
| P4 | `EXTRACT(EPOCH FROM (a - b))` | `typed` | `Extract(ExtractEpoch, Op(a, "-", b))` |
| P5 | `(array_agg(x ORDER BY y))[1]` | `typed` | `Index(ArrayAgg(x).OrderBy(y), 1)` |
| P6 | `jsonb ->> 'k'`, `json_agg(json_build_object(...) ORDER BY ...)` | `typed` | `Op(f, "->>", "k")`; `JSONAgg(...)` with `OrderBy` |
| P7 | `FROM jsonb_array_elements_text(col) AS name` + select that column | `typed` | `As(Func[string](...), "name")` in `From`, then `squill.C("name")` for the column |
| P8 | `WITH RECURSIVE t AS (anchor UNION ALL step)` | `fragment` | `WithRecursive` + `DB.UnionAll`; the `depth + 1` leaf is `Raw` |
| P9 | `INSERT … ON CONFLICT (c) DO UPDATE SET … WHERE …` | `typed` | upsert builder incl. the predicate |
| P10 | `SELECT … FOR UPDATE SKIP LOCKED` | `typed` | `.ForUpdate().SkipLocked()` |
| P11 | `($1 = '' OR col ILIKE '%' || $1 || '%')` optional filter | `typed` | `Or(col.Eq(""), col.ILike(...))` — binds the value twice, which is fine |
| P12 | `MERGE INTO …` / data-modifying CTE (`WITH x AS (UPDATE … RETURNING …)`) | `raw` | no node; keep `RawSQL` |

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
| S4 | `datetime('now', '-35 minutes')` | `raw` | SQLite has no interval type and `datetime()` takes a **string modifier**; no node, keep `Raw` (the one real SQLite gap) |
| S5 | `json_extract(col, '$.k')` | `typed` | `Func[string]("json_extract", col, "$.k")`; the path is a bound argument |
| S6 | `… WITHOUT ROWID` | `typed` | `CreateTable(...).WithoutRowID()` (DDL) |
| S7 | `… STRICT` | `typed` | `CreateTable(...).Strict()` (DDL); one option per statement, squill rejects a comma list |

## Behaviour that is not a gap

| Behaviour | Why it looks like a bug |
|---|---|
| A reused placeholder binds twice | `Raw("(? = '' OR col = ?)", v, v)` renders `$1`/`$2`; PG accepts the extra parameter. Count `?` consumed, not distinct placeholders. |
| `Raw` rejects PG-native `$1` when args are given | squill numbers placeholders itself; `Raw` takes `?`. Using `$n` as a literal only works with no args, and then it is wrong on every other dialect. |
| `LIMIT`/`OFFSET` are inlined, not bound | deliberate: `uint64` is type-safe and avoids Oracle 12.1 bind quirks |
| `Raw` with a string argument renders it verbatim | that is the escape hatch; use `Field`/`C`/`Func` when identifiers must be quoted per dialect |
