# Catalog: sources and how to harvest

The catalog answers "what exists per dialect, and what is left for us to
build?" in two layers:

1. **Constructs** — `catalog/constructs.json` (curated, human-maintained).
   Every statement, clause, expression form, predicate, aggregate/window
   concept we intend to support. `status` is `implemented` or `planned`;
   `dialects` lists where the construct applies (`"all"` or a list of ids).
   Dialect behavior (native / emulated / unsupported) stays in
   `features.go` — this file is the inventory, not the capability matrix.
2. **Functions** — `catalog/functions/<dialect>.json` (harvested snapshots).
   Raw lists dumped from each engine's own metadata so we know the full
   universe that generic `Func[T]` must cover, plus progress on curated typed
   wrappers (tracked as constructs such as `fn.catalog.scalar`).

The dashboard and landing page are generated automatically by `cmd/site` in the
GitHub Pages workflow on every push to `main` (`index.html`, `catalog.html`,
`coverage.html`, `coverage.txt` into `_site/` — nothing generated is committed):

```powershell
go run ./cmd/catalog          # validate + print progress summary (CI step)
go test ./... -cover
# optional local Pages preview:
go test ./... -count=1 -coverprofile=coverage.out
go run ./cmd/site -out _site -coverage coverage.out
```

After implementing a construct: change its `status` to `implemented` in
`catalog/constructs.json` and commit it. Committing a harvested
`catalog/functions/<dialect>.json` snapshot works the same way — the Pages
workflow picks both up on push; there is no generated HTML to update by hand.

## Snapshot format

`catalog/functions/<dialect>.json`:

```json
{
  "dialect": "sqlite",
  "source": "PRAGMA function_list",
  "harvested_at": "2026-12-21",
  "server_version": "3.x.y",
  "functions": [ { "name": "abs", "n_arg": 1, "type": "s", "enc": "utf8" } ]
}
```

`dialect` must be one of the ids in `catalog/constructs.json`
(`postgresql`, `mysql`, `sqlite`, `oracle12`, `oracle11`). The dashboard only
needs `functions` length + metadata, so per-item fields can be dialect-specific.
Snapshots are version snapshots, not live — note the harvested server version
and date in each file.

## Harvest queries

| Dialect | File | Source | Command (repo root) |
|---|---|---|---|
| PostgreSQL | `catalog/harvest/postgres.sql` | `pg_catalog.pg_proc` + `pg_get_function_*` | `psql "$DATABASE_URL" -At -f catalog/harvest/postgres.sql > catalog/functions/postgresql.json` |
| SQLite | `catalog/harvest/sqlite.sql` | `PRAGMA function_list` | `sqlite3 :memory: < catalog/harvest/sqlite.sql > catalog/functions/sqlite.json` |
| Oracle | `catalog/harvest/oracle.sql` | `V$SQLFN_METADATA` | `sqlplus -s user/pass@db @catalog/harvest/oracle.sql > catalog/functions/oracle12.json` |
| MySQL | `catalog/harvest/mysql.sql` | `mysql.help_topic` heuristic (cross-check official docs index) | `mysql -N -B -e "source catalog/harvest/mysql.sql" > catalog/functions/mysql.json` |

### Authoritative reference for constructs (not harvested — curated)

- **PostgreSQL**: docs "SQL Commands" + "Functions and Operators"; grammar
  `src/backend/parser/gram.y`; `pg_operator` for operators.
- **MySQL**: docs "Statements" + "Functions and Operators"; grammar
  `sql/sql_yacc.yy`.
- **SQLite**: docs "SQL As Understood By SQLite" (syntax diagrams per statement
  and expression) + "Built-In Scalar / Aggregate / Window Functions"; `parse.y`.
- **Oracle**: docs "SQL Language Reference" (statements, functions, operators,
  expressions); no public grammar.
- Cross-checks: SQLGlot `sqlglot/dialects/*.py`, ANTLR grammars-v4, jOOQ
  dialect feature docs. Never the primary spec.

## Adding a new construct entry

```json
{
  "id": "select.lateral",
  "area": "select",
  "kind": "clause",
  "node": "Lateral / CrossJoinLateral",
  "status": "planned",
  "dialects": ["postgresql", "mysql", "oracle12", "oracle11"]
}
```

Rules enforced by `go run ./cmd/catalog` (and `cmd/site` when building Pages):

- unique `id`; non-empty `area`, `kind`, `node`
- `status` is `implemented` or `planned`
- `dialects` is `"all"` or a non-empty list of known dialect ids
- no unknown JSON fields; `version` must be `1`

Areas are displayed in this order: select, insert, update, delete, set-ops,
cte, predicates, expressions, functions, aggregates, window, raw, ddl, exec
(unknown areas are appended alphabetically).
