# Catalog: sources and how to harvest

The catalog answers "what exists per dialect, and what is left for us to
build?" in two layers:

1. **Constructs** — `catalog/constructs.json` (curated, human-maintained).
   Every statement, clause, expression form, predicate, aggregate/window
   concept we intend to support. `status` is `implemented` or `planned`;
   `dialects` lists where the construct applies (`"all"` or a list of ids).
   Dialect behavior (native / emulated / unsupported) stays in
   `features.go` — this file is the inventory, not the capability matrix.
2. **Functions** - `catalog/functions/<dialect>.json` (harvested snapshots).
   Raw lists dumped from each engine's own metadata so we know the full
   universe that generic `Func[T]` must cover, plus progress on curated typed
   wrappers (tracked as constructs such as `fn.catalog.scalar`).
3. **Types** - `catalog/types/<dialect>.json` (harvested/static snapshots).
   Dialect-specific type inventories (e.g. PostgreSQL `jsonb`, `inet`,
   ranges, arrays) for `NativeType`, dialect type constants and the future
   schema codegen type mapping. PostgreSQL and MySQL are harvested from the
   server; SQLite's file is static (SQLite has no server type catalog; STRICT
   table types + affinity rules); Oracle types come from `DBA_TAB_COLUMNS` scalar `DATA_TYPE` families + documented additions (see `catalog/harvest/oracle_types.sql`).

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
Snapshots are version snapshots, not live - note the harvested server version
and date in each file.

`catalog/types/<dialect>.json`:

```json
{
  "dialect": "postgresql",
  "source": "pg_catalog.pg_type",
  "harvested_at": "2026-12-21",
  "server_version": "16.16",
  "types": [ { "name": "jsonb", "sql": "jsonb", "kind": "base", "category": "U", "array": "jsonb[]" } ]
}
```

`cmd/catalog` validates snapshots (`LoadTypes`) and prints harvested counts;
missing snapshots are reported as `not harvested`. Current snapshots:
PostgreSQL 16.16 (74 base/domain/enum/range types, excluding internals),
MySQL 8.4.13 (41 types: normalized `Data Types` help topics +
`INFORMATION_SCHEMA.COLUMNS` system usage + documented spatial types),
SQLite static STRICT types (6), Oracle 12c+ (26 types) and Oracle 11g
(24 types) snapshots harvested from `DBA_TAB_COLUMNS` (normalized built-in
scalar `DATA_TYPE` values) + documented additions (`ALL_TYPES` is internal
object/collection types, not scalar types).

## Harvest queries

| Dialect | File | Source | Command (repo root) |
|---|---|---|---|
| PostgreSQL | `catalog/harvest/postgres.sql` | `pg_catalog.pg_proc` + `pg_get_function_*` | `psql "$DATABASE_URL" -At -f catalog/harvest/postgres.sql > catalog/functions/postgresql.json` |
| PostgreSQL types | `catalog/harvest/postgres_types.sql` | `pg_catalog.pg_type` + `format_type` | `psql "$DATABASE_URL" -At -f catalog/harvest/postgres_types.sql > catalog/types/postgresql.json` |
| SQLite | `catalog/harvest/sqlite.sql` | `PRAGMA function_list` | `sqlite3 :memory: < catalog/harvest/sqlite.sql > catalog/functions/sqlite.json` |
| SQLite types | static snapshot `catalog/types/sqlite.json` | STRICT table types (no server type catalog) | edited manually; affinity rules noted in `notes` |
| Oracle | `catalog/harvest/oracle.sql` | `V$SQLFN_METADATA` (emits TSV rows; convert to `catalog/functions/oracle12.json`, see script header) | `docker exec -i squill-oracle sqlplus -S "/ as sysdba" < catalog/harvest/oracle.sql > oracle_dump.tsv` |
| MySQL | `catalog/harvest/mysql.sql` | `mysql.help_topic` heuristic (cross-check official docs index) | `mysql -N -B -e "source catalog/harvest/mysql.sql" > catalog/functions/mysql.json` |
| MySQL types | `catalog/harvest/mysql_types.sql` | `mysql.help_topic` (`Data Types` category, normalized) + `INFORMATION_SCHEMA.COLUMNS` + documented spatial types | `mysql -N -B -e "source catalog/harvest/mysql_types.sql" > catalog/types/mysql.json` |
| Oracle types | `catalog/harvest/oracle_types.sql` | `DBA_TAB_COLUMNS` scalar `DATA_TYPE` (normalized) + documented additions (TSV rows; convert to `catalog/types/oracle12.json` / `oracle11.json`) | `docker exec -i squill-oracle sqlplus -S "/ as sysdba" < catalog/harvest/oracle_types.sql > oracle_types.tsv` |

### Docker recipe (how the committed snapshots were harvested)

Disposable containers work fine (for example from WSL Alpine with Docker):

```sh
# PostgreSQL (snapshot: 16.16, 3287 functions/aggregates/windows from pg_proc)
docker run -d --name squill-pg -e POSTGRES_USER=root -e POSTGRES_PASSWORD=root -e POSTGRES_DB=postgres postgres:16
docker exec -i squill-pg psql -U root -d postgres -At < catalog/harvest/postgres.sql > catalog/functions/postgresql.json

# MySQL (snapshot: 8.4.13, 456 help topics under the Functions category tree)
docker run -d --name squill-mysql -e MYSQL_ALLOW_EMPTY_PASSWORD=yes -e MYSQL_DATABASE=test mysql:8.4
# wait until mysqladmin ping succeeds, then:
docker exec -i squill-mysql mysql -uroot -N -B < catalog/harvest/mysql.sql > catalog/functions/mysql.json

# SQLite (snapshot: 3.54.1, 188 functions from PRAGMA function_list) — e.g. via modernc.org/sqlite

# Oracle Free (snapshot: Oracle AI Database 26ai Free 23.26.4.0.0, 1462 rows from V$SQLFN_METADATA)
docker run -d --name squill-oracle -e ORACLE_PASSWORD=oracle -p 1521:1521 gvenzl/oracle-free:23-slim
# wait until `docker exec squill-oracle healthcheck.sh` succeeds, then:
docker exec -i squill-oracle sqlplus -S "/ as sysdba" < catalog/harvest/oracle.sql > oracle_dump.tsv
# convert the BANNER + FN TSV rows to catalog/functions/oracle12.json (see oracle.sql header)
# Oracle 11g XE (snapshot: Oracle Database 11g XE 11.2.0.2.0, 921 rows from V$SQLFN_METADATA)
docker run -d --name squill-oracle11 -e ORACLE_PASSWORD=oracle gvenzl/oracle-xe:11-slim
# wait for `docker exec squill-oracle11 healthcheck.sh`, then:
docker exec -i squill-oracle11 sqlplus -S "/ as sysdba" < catalog/harvest/oracle.sql > oracle11_dump.tsv
# convert the BANNER + FN TSV rows to catalog/functions/oracle11.json (dialect "oracle11")
```

Committed snapshots: `oracle12.json` from Oracle Free (26ai Free 23.26.4.0.0,
1462 rows) and `oracle11.json` from Oracle 11g XE (11.2.0.2.0, 921 rows). Both
use the same `V$SQLFN_METADATA` query and record their exact `server_version`.

### Statement / DDL syntax is curated, not harvested

Engines do not expose their SQL grammar (DDL clauses, `ALTER` forms, view
/ sequence syntax) through metadata, so statement and DDL constructs are
**curated by hand** in `catalog/constructs.json` from the authoritative
references below. Only **function** inventories (`pg_proc`,
`mysql.help_topic`, `PRAGMA function_list`, `V$SQLFN_METADATA`) and **type**
catalogs (`pg_type`, `DBA_TAB_COLUMNS`, `INFORMATION_SCHEMA.COLUMNS`) are
harvested snapshots. During implementation we probe real engines to confirm
each rendering, but those probes are validation, not committed harvests.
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
