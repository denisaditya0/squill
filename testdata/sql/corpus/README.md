# Corpus rules (read before adding SQL)

Purpose: `testdata/sql/corpus/*.sql` is (a) a review artefact — what squill can
express for real constructs, per dialect — and (b) the input set for `0.6.0`'s
SQL-first import, which must parse and re-render each statement for its dialect
before it may claim support.

Because two people (or agents) edit this at once, the rules below are enforced
by `corpus_test.go`. Run it before every commit:

```powershell
go test . -run TestCorpus -count=1
```

## Files and placeholders

| File | Dialect id | Placeholders |
|---|---|---|
| `postgresql.sql` | `postgresql` | `$1`, `$2`, … |
| `mysql.sql` | `mysql` | `?` |
| `sqlite.sql` | `sqlite` | `?` |
| `oracle.sql` | `oracle12` / `oracle11` | `:1`, `:2`, … |

A `$n` placeholder in the MySQL or SQLite file fails the build — that is the
usual symptom of pasting a PostgreSQL statement.

## Tag ranges (append-only, never reuse or renumber)

| Prefix | Range in use | Next free |
|---|---|---|
| `P` | P1–P12 | **P13** |
| `M` | M1–M9 | **M10** |
| `S` | S1–S7 | **S8** |
| `O` | O1–O5 | **O6** |

Take the next free number, append the block at the end of the file, and do not
reorder or reformat existing statements — the corpus is read by tag, so a
reordered diff only creates merge conflicts.

## Block shape

```sql
-- M10 what it is, in one line; mention the dialect version if it matters
SELECT ...
FROM ...
WHERE ... = ?;
```

- The comment line **must** start with `-- <TAG> `; the tag is `[A-Z][0-9]+`.
- One statement per tag, terminated with `;`, even when the description spans
  lines.
- LF endings, trailing newline, no tabs for alignment.
- Keep the SQL runnable against a plain schema (no vendor extensions the
  dialect does not have, no psql/mysql client meta-commands).

## Documentation row

Every tag needs one row in [`docs/sql-corpus.md`](../sql-corpus.md), in the
dialect's table, with the same tag:

```
| M10 | `DATE_FORMAT(created_at, '%Y-%m')` | `typed` | `Func[string]("DATE_FORMAT", col, "%Y-%m")` |
```

Status is a claim about squill, not about the SQL:

| Status | Means | Evidence expected |
|---|---|---|
| `typed` | a squill node renders this statement with no raw fragment | name the node(s) in Notes; ideally a rendering twin exists |
| `fragment` | the statement is built, one leaf is `squill.Raw` | say which leaf, and what it cannot express |
| `raw` | no node; the whole statement is `RawSQL` | say what shape would be needed |

If you cannot check the twin, mark `fragment` and say so rather than claiming
`typed` — a wrong `typed` is worse than an honest `fragment`, because the next
port trusts it.

## Boundaries

- Cast/interval/limit behaviour that looks like a bug goes in the *Behaviour
  that is not a gap* table, not as a new construct.
- A construct that squill cannot express **and never will** belongs here as
  `raw`; one that might be added later is a catalog `planned` row
  (`catalog/constructs.json`), not a corpus status change.
- Do not add a statement whose only purpose is to test squill's error paths —
  the corpus is real-world SQL.
