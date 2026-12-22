# Codegen (`cmd/squill-gen`) - design specification

Status: **`0.3.0`-`0.3.7` released** (`v0.3.0`-`v0.3.7`); **`0.3.8`** (post-audit
codegen hardening, [`audit-0.3.7.md`](audit-0.3.7.md)) implemented on `main`, tag
pending. Next is `0.4.0` (pre-1.0 API hardening), which carries the deferred
core/exec/site/CI audit items. Companion to
[`docs/roadmap.md`](roadmap.md) §Handoff to `0.3.0` and
[`docs/security.md`](security.md) §8.

Codegen turns a schema description into squill schema constants - and nothing
else. It is the answer to "where do `Table`/`Field` values come from?" in a
language without macros: the values are **generated Go**, checked by the
compiler, reviewed like any other code.

## Goals

1. Generate `squill.NewTable` / `squill.NewField[T]` declarations (and
   optional row structs) from:
   - **`-ddl`** - SQL DDL text, offline, parsed in-process;
   - **`-json`** - a `squill-schema/1` document, offline;
   - **`-dsn`** - a live database through `database/sql`.

`0.3.0` implements `-json`; `0.3.1` adds the PostgreSQL `-ddl` parser; `0.3.3`
adds `harvest` (PostgreSQL); `0.3.4` adds `-dsn` and promotes the generator to
public **`squill/gen`**.
2. Zero third-party dependencies in this module. A database driver is linked
   by the *caller*, never by squill (see [`-dsn`](#-dsn-live-introspection)).
3. Deterministic, `gofmt`-clean output: regenerating against the same input is
   a byte-identical no-op.
4. Fail closed. Unsupported or unrecognized input is an error with a source
   position - never a silent skip, never a guessed type.

## Non-goals

- Not an ORM: no relations, lazy loading, identity map, sessions
  (`AGENTS.md` → *Do not*).
- No query generation, no SQL string emission with values, no migrations
  (`0.5.x`), no SQL parsing for advisory/import (`0.6.0`).
- No fake/replayed database. jOOQ's `DDLDatabase` applies scripts to an
  in-memory H2 and reverse-engineers the result; we build the schema model
  directly - fewer moving parts, identical determinism, no hidden engine.
- No index/constraint re-emission, no DDL authoring. Indexes are read for
  future advisor work (`0.6.0`) and otherwise ignored.

## Trust boundaries

Applies [`docs/security.md`](security.md) §8:

- **Generated identifiers are code.** They enter the codebase through review
  and go through `Table`/`Field` only - never interpolated into SQL text.
- **The generator never builds SQL from input.** Introspection queries are
  constants (from `catalog/harvest/*.sql`); DDL/JSON input is parsed, never
  executed.
- **Secrets never reach argv, output or errors.** `-dsn` accepts only
  `env:NAME` or `file:PATH`; a literal DSN is rejected with an error that
  repeats neither the value nor its length.
- **Live reads are read-only, scoped and bounded.** One connection, session set
  read-only, schema-scoped queries, context deadline (default 30s).
- **Output contains no metadata** - no timestamps, no server versions, no
  DSN. Both for determinism and to avoid fingerprinting schemas into source
  control.

## Package layout

| Phase | Layout |
|---|---|
| `0.3.0`-`0.3.3` | `internal/codegen` (model, sources, generator) + `cmd/squill-gen` (thin CLI) |
| `0.3.4`+ | **`gen/`** = public `github.com/denisaditya0/squill/gen`; `cmd/squill-gen` stays a thin wrapper; `gen.Config` is frozen at `0.3.4` |

Keeping the API internal until the live path exists avoids freezing `Config`
against an incomplete picture, and avoids documenting a public package twice.

```go
// squill/gen (public from 0.3.4)
type Config struct {
    Dialect   string        // "postgresql" | "mysql" | "sqlite" | "oracle12" | "oracle11"
    Package   string        // Go package name for the generated files
    Out       string        // output directory
    Schema    []string      // namespaces to include (source-specific default)
    Tables    []string      // optional include list (Go-agnostic SQL names)
    Exclude   []string      // optional exclude list
    Rows      bool          // emit row structs with `db` tags
    RowSuffix string        // struct name suffix (default "Row")
    NullStyle string        // "pointer" (default) | "sql"
    Strict    bool          // unknown SQL types are errors instead of warnings
    Driver    string        // database/sql driver name; -dsn only
    DSN       string        // "env:NAME" or "file:PATH"; -dsn only
    Timeout   time.Duration // default 30s
}

type Introspector interface {
    Describe(ctx context.Context, f Filter) (Schema, error)
}

func Run(ctx context.Context, cfg Config) error
func Generate(s Schema, cfg Config) (files map[string][]byte, err error)
```

`Run` = pick exactly one `Introspector` from the flags → `Describe` →
`Generate` → write files. `Generate` is pure: same `Schema` + `Config` always
yields the same bytes, which is what makes the determinism test cheap.

## CLI

Exactly one source flag is required. Flags whose slice has not landed fail
closed with `not implemented in <version> (planned for <version>)`; they are
never silently ignored.

| Flag | Since | Meaning |
|---|---|---|
| `-json PATH` | `0.3.0` | schema source: `squill-schema/1` JSON or `squill-harvest/1` TSV |
| `-dialect ID` | `0.3.0` | optional with `-json` (taken from the document); required for other sources |
| `-pkg NAME` | `0.3.0` | required; generated package name |
| `-out DIR` | `0.3.0` | required; created if missing |
| `-types PATH` | `0.3.0` | type map file; default `catalog/codegen/<dialect>.json` |
| `-schema NAME` | `0.3.0` | repeatable; namespace filter (also `harvest`'s scope; `*` = all user namespaces) |
| `-table`, `-exclude` | `0.3.0` | repeatable; table filters (`path.Match`, may be `schema.table`) |
| `-null-style` | `0.3.0` | `pointer` (default) or `sql` (`sql.Null[T]`); takes effect with `-rows` in `0.3.2` |
| `-strict` | `0.3.0` | unknown SQL type → error instead of warning + alias |
| `-version` | `0.3.0` | print version |
| `-ddl PATH` | `0.3.1` | DDL file; repeatable, applied in order (all five dialects from `0.3.6`) |
| `harvest` (subcommand) | `0.3.3` | print read-only introspection SQL (`squill-harvest/1` stream); all five dialects from `0.3.5` |
| `-rows` | `0.3.2` | also emit `rows.go` with `db:"column"` tags for `exec.StructScan` |
| `-row-suffix` | `0.3.2` | struct name suffix, default `Row` (`users` → `UsersRow`) |
| `-dsn env:NAME` | `0.3.4` | live introspection; literal DSN rejected |
| `-driver NAME` | `0.3.4` | `database/sql` driver name (must be linked by the caller) |
| `-timeout` | `0.3.4` | live introspection deadline |

Exit codes: `0` success, `1` failure, `2` usage error. Diagnostics to stderr in
one shape:

```text
squill-gen: schema.sql:12:5: unsupported DDL statement "CREATE INDEX"
squill-gen: warning: unknown SQL type "ltree" for public.docs.path (generated as Ltree)
squill-gen: gen: generated identifier "UsersID" collides (column users.id and column users.i_d)
```

### Build integration

`go:generate` is the Go equivalent of the jOOQ Maven/Gradle plugins - pin the
generator version in the directive:

```go
//go:generate go run github.com/denisaditya0/squill/cmd/squill-gen@v0.3.4 -ddl schema.sql -dialect postgresql -pkg dbschema -out ./dbschema -rows
```

For live introspection, `go run` cannot link a driver squill does not require,
so keep a tiny `tools/gen/main.go` in your module (see [`-dsn`](#-dsn-live-introspection-through-databasesql))
and point the directive at it (`go run ./tools/gen`). That keeps the driver in
your module, pinned by your `go.mod`, exactly like `jooqCodegen("...")`.

## Schema model

```go
type Schema struct {
    Dialect string
    Names   []Namespace
}

type Namespace struct {
    Name   string
    Tables []Table
}

type Table struct {
    Name       string
    Columns    []Column
    PrimaryKey []string
    Unique     [][]string
    ForeignKeys []ForeignKey
}

type Column struct {
    Name     string
    SQLType  string // verbatim source type text, e.g. "numeric(12,2)", "text[]"
    Nullable bool
    Default  string // informational only; never emitted as SQL
    Identity bool   // serial/identity/auto_increment
}

type ForeignKey struct {
    Columns    []string
    RefTable   string
    RefColumns []string
    OnDelete   string // lowercase, informational
}
```

Diagnostics metadata (`source`, `server_version`, `harvested_at`) is carried on
a separate struct for logging and **must not** reach generated output.

## Schema JSON v1

`-json` accepts either a `squill-schema/1` JSON document or a
`squill-harvest/1` TSV stream (detected by the first non-space byte: `{` means
JSON). Both feed the same schema model, so hand-written and harvested inputs
are equivalent.

```json
{
  "format": "squill-schema/1",
  "dialect": "postgresql",
  "namespaces": [
    {
      "name": "public",
      "tables": [
        {
          "name": "users",
          "columns": [
            { "name": "id", "type": "bigint", "nullable": false, "identity": true },
            { "name": "email", "type": "text", "nullable": false }
          ],
          "primary_key": ["id"],
          "unique": [["email"]],
          "foreign_keys": [
            { "columns": ["org_id"], "ref_table": "orgs", "ref_columns": ["id"], "on_delete": "cascade" }
          ]
        }
      ]
    }
  ]
}
```

Rules:

- `format` must be `squill-schema/1`; unknown versions are an error.
- `dialect` must be one of the ids in `features.go` / `catalog/constructs.json`.
- Array order is authoritative: `namespaces`, `tables`, `columns` and
  `primary_key` keep source order; the generator sorts for output.
- `nullable` is required; `identity`, `unique`, `foreign_keys` are optional.
- Unknown `type` strings are legal input - mapping decides (see
  [type mapping](#type-mapping)); unmapped types become named `[]byte` aliases
  with a warning, never silence.
- A `name` containing a NUL is rejected. Tabs are only constrained by the
  harvest TSV path (`0.3.3`).
- Unrecognized keys are errors (not warnings), so a typo cannot silently drop
  a column attribute.

## Harvest: live introspection without a driver

`harvest` **prints SQL**. The user runs it with whatever client they already
have, and feeds the result back to `-json`:

```sh
go run ./cmd/squill-gen harvest -dialect postgresql -schema public > introspect.sql
psql "$DATABASE_URL" -At -f introspect.sql > schema.tsv
go run ./cmd/squill-gen -json schema.tsv -dialect postgresql -pkg dbschema -out internal/dbschema
```

All five built-in dialects are implemented (`0.3.5`). The query returns one
single-column row per line, so each client just has to print raw values:

| Dialect | Source catalog | Client invocation |
|---|---|---|
| PostgreSQL | `pg_class` / `pg_attribute` / `pg_index`, `format_type` | `psql -At -f introspect.sql` |
| MySQL | `information_schema.columns` (`column_type`), `key_column_usage` | `mysql -N -B -r < introspect.sql` (`-r` is required: batch mode otherwise escapes tabs as `\t`) |
| SQLite | `sqlite_master` + `pragma_table_info` | `sqlite3 app.db < introspect.sql` |
| Oracle 12c+/11g | `all_tables` / `all_tab_columns` / `all_constraints` | `sqlplus -S user/pw@service` with `SET PAGESIZE 0 FEEDBACK OFF HEADING OFF LINESIZE 32767 TRIMSPOOL ON` prepended |

`-schema` is repeatable; `*` means all user namespaces. MySQL defaults to
`DATABASE()`, Oracle to `SYS_CONTEXT('USERENV','CURRENT_SCHEMA')` (names fold to
upper case), SQLite has only `main`, PostgreSQL defaults to `public`.

### `squill-harvest/1` stream

One row per column, tab-separated, seven fields:

```text
namespace  table  column  type  nullable  primary_key  position
```

`#` lines are metadata: `#squill-harvest/1` and `#dialect<TAB><id>`. Columns are
ordered by `position`, not by row order. `nullable`/`primary_key` accept
`0`/`1` or `f`/`t`.

```text
#squill-harvest/1
#dialect	postgresql
public	users	id	bigint	0	1	1
public	users	email	text	0	0	2
```

- A **single expression** per row** means no `-F`/separator flags:
  `psql -At`, `mysql -N -B -r`, `sqlite3` and `sqlplus` print it verbatim.
- Identifiers containing a tab or newline are **rejected** (field count
  mismatch), never guessed: fail closed.
- Harvest carries **columns and primary keys only**. Unique constraints,
  foreign keys and identity flags need `-ddl` or a hand-written JSON document;
  the generator ignores those fields today, so generated output is identical
  either way.
- The query is read-only and schema-scoped (`-schema` repeatable, `*` = all
  non-system namespaces). It is printed, never executed by squill: no driver,
  no DSN, `go.mod` untouched, works air-gapped and with least-privilege
  accounts.
- Schema names never appear in the SQL comment header (a newline could break
  out of `--`), and `sqlLiteral` follows the core rules: control chars/NUL
  rejected everywhere, `\` rejected for PostgreSQL/MySQL, non-ASCII rejected for
  MySQL. A name that cannot be represented safely is an error, not mangled SQL.
- Live introspection caps the stream at 1,000,000 rows / 256 MiB and the default
  30s deadline; a huge or hostile catalog fails with a clear error instead of
  exhausting memory.

CI runs the loop against real servers in the **Codegen live** workflow
(`.github/workflows/codegen-live.yml`, manual/weekly): PostgreSQL, MySQL and
SQLite each create the fixture schema, run `harvest` through the vendor client,
generate, and diff against the committed fixtures. Oracle stays a manual
`sqlplus` check (image too heavy for hosted runners).

Live verification status: PostgreSQL 16.16, sqlite3, MySQL 8.4.13, Oracle 26ai
Free and Oracle 11g XE have been run end to end. Captured output is committed
(`pg_live16.tsv`, `sqlite_live.tsv`, `mysql_live.tsv`, `oracle12_live.tsv`,
`oracle11_live.tsv`) and tests assert the PostgreSQL/SQLite/MySQL captures
generate the same code as the hand-written fixtures. The Oracle captures are
`SYS.OBJ$` (26ai) and `SYS.USER$`/`SYS.ALERT_QT` (11g) samples pinning real
`NUMBER`/`VARCHAR2`/`DATE`/`RAW` spellings and one declared primary key.

This is the recommended production path: it keeps credentials in tools that
are already audited and needs no new dependency.

## `-dsn`: live introspection through `database/sql`

`0.3.4` adds the one-command form. It works **only** if the caller linked a
driver, which is the Go equivalent of jOOQ's `jooqCodegen("...")` dependency
scoping:
```go
// The user's own module owns the driver. squill never does.
package main

import (
    "context"
    "os"

    "github.com/denisaditya0/squill/gen"
    _ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
    err := gen.Run(context.Background(), gen.Config{
        Dialect: "postgresql", Schema: []string{"public"},
        Driver: "pgx", DSN: "env:SQUILL_DSN",
        Package: "dbschema", Out: "internal/dbschema",
    })
    if err != nil {
        os.Exit(1)
    }
}
```

Without a linked driver, the error names the problem and the fix (checked by
tests):

```text
squill-gen: gen: driver "pgx" is not linked into this binary (sql: unknown
driver "pgx" (forgotten import?)); build your own main importing a driver -
see docs/codegen.md §-dsn
```

The DSN is never accepted literally:

- `-dsn env:NAME` reads the environment variable `NAME`.
- `-dsn file:PATH` reads the first line of a file (e.g. a mounted secret).
- Anything else (`postgres://user:pw@...`) is rejected before any connection
  attempt, so credentials cannot leak through `ps` or shell history. Errors
  repeat the driver name and rule, never the DSN value (tested).

Driver naming is the driver's, not the module's: `pgx` registers `pgx`,
`lib/pq` registers `postgres`, `modernc.org/sqlite` registers `sqlite`.

Operational rules:

- Exactly one connection (`SetMaxOpenConns(1)`), closed via `defer db.Close()`,
  with a context deadline (default 30s, `-timeout`).
- Session set read-only per dialect before introspection:
  PostgreSQL `SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY`;
  MySQL `SET SESSION TRANSACTION READ ONLY`; SQLite `PRAGMA query_only=ON`;
  Oracle `SET TRANSACTION READ ONLY`. The same `squill-harvest/1` query as
  `harvest` is executed, so the two paths cannot drift.
- Every introspection scan target is `sql.NullString` - text only, never a
  driver-typed value. This keeps the fake-driver tests faithful and keeps
  driver variance out of generated code.
- Errors name the failing step (read-only session, introspection query), never
  bound values. Any resolved DSN that a driver error echoes - or just the
  password, raw or percent-encoded - is replaced with `<dsn>` before the error is
  wrapped (tested).
- Oracle's `SET TRANSACTION READ ONLY` is transaction-scoped, so Oracle
  introspection runs inside an explicit transaction; the other dialects use
  session settings. A `file:` DSN holds one line (trailing newline OK), is read
  with a 64 KiB cap, and extra non-empty lines are rejected.

Parity is verified with `scripts/livecheck.ps1`, which builds a throwaway
module with the driver linked and calls `gen.Run`: against PostgreSQL 16.16,
**`pgx` and `lib/pq` produced byte-identical `schema.go` and `rows.go`**.

## DDL subset

`-ddl` parses DDL text with a hand-written, positioned scanner. All five
dialects are supported (`0.3.6`); everything outside the documented subset
**fails closed**.

Supported (`0.3.1` PostgreSQL, `0.3.6` MySQL/SQLite/Oracle):

```sql
CREATE TABLE [IF NOT EXISTS] [schema.]name (
    col type [NOT NULL | NULL] [DEFAULT expr] [PRIMARY KEY] [UNIQUE]
             [REFERENCES t [(c)] [ON DELETE action] [ON UPDATE action]]
             [GENERATED {ALWAYS|BY DEFAULT} AS IDENTITY],
    [CONSTRAINT name] PRIMARY KEY (a, b),
    [CONSTRAINT name] UNIQUE (a),
    [CONSTRAINT name] FOREIGN KEY (a) REFERENCES t (b),
    [CONSTRAINT name] CHECK (expr)            -- parsed, recorded nowhere, not enforced
);
CREATE SCHEMA [IF NOT EXISTS] name;           -- accepted; namespaces are created on demand
ALTER TABLE name ADD [COLUMN] ...             -- single-column add only
DROP TABLE [IF EXISTS] name [, ...] [CASCADE|RESTRICT]  -- parsed and ignored
USE name;                                     -- MySQL only: sets the default namespace
```

`type` is captured verbatim (collapsed whitespace) up to the next constraint
keyword, so `varchar(120)`, `numeric(12,2)`, `timestamp(6) with time zone`,
`bigint unsigned`, `enum('a','b')` and `text[]` all survive to the type map.
`PRIMARY KEY` and identity columns are normalized to `NOT NULL` (SQL semantics);
`CHECK` bodies are skipped with balanced parentheses. Strings follow standard SQL
only - no backslash escapes.

Per-dialect surface:

| Dialect | Adds |
|---|---|
| PostgreSQL | baseline above; `SERIAL`/`BIGSERIAL`, `GENERATED ... AS IDENTITY`, `WITH (options)` tables |
| MySQL | backtick identifiers, `AUTO_INCREMENT` (identity), `UNSIGNED`/`ZEROFILL` type words, inline `ENUM`/`SET`, `ON UPDATE CURRENT_TIMESTAMP`, `KEY`/`INDEX`/`FULLTEXT`/`SPATIAL` table elements (parsed, ignored), `UNIQUE KEY name (...)`, table options (`ENGINE=`, `DEFAULT CHARSET=`, `COLLATE=`, `AUTO_INCREMENT=`, `COMMENT=`, `ROW_FORMAT=`...) |
| SQLite | `WITHOUT ROWID`, `STRICT`, `AUTOINCREMENT` (identity), affinity type names |
| Oracle 12c/11g | `VARCHAR2`/`NUMBER`/`DATE`/`RAW`/`CLOB`/`BLOB`, `GENERATED ... AS IDENTITY`, `ENABLE`/`DISABLE`, `USING INDEX [TABLESPACE]`, `DEFERRABLE`/`INITIALLY`, `NOVALIDATE`, `SEGMENT CREATION`, `PCTFREE`/`INITRANS`/`STORAGE (...)`, `TABLESPACE` |

**Namespace qualification**: PostgreSQL defaults to `public` and SQLite to
`main`; MySQL and Oracle require `schema.table` (or a preceding `USE` for
MySQL) because an offline script cannot know the connected database/schema.
Unqualified names there are an error, not a guess.

Ignored statements (documented allowlist): `CREATE INDEX` (incl. `UNIQUE`),
`CREATE EXTENSION`, `CREATE SEQUENCE`, `COMMENT ON`, `GRANT`, `REVOKE`, `SET`,
`DROP TABLE`, and bare `--`/`/* */` comments (block comments nest).

Immediately rejected: `CREATE TYPE`, `CREATE VIEW`, `CREATE TABLE ... AS`,
`CREATE TEMPORARY TABLE`, `PARTITION BY`, `INHERITS`, generated stored columns
(`GENERATED ALWAYS AS (expr) STORED`), `ORGANIZATION EXTERNAL`, triggers,
unbalanced parentheses, duplicate tables/columns/primary keys, and anything
unrecognized. `-strict` does not relax the allowlist; it only affects unknown
SQL *types*.

Identifier folding follows the dialect, because it changes generated names:

| Dialect | `CREATE TABLE Users` → table name |
|---|---|
| PostgreSQL | `users` (unquoted folds down) |
| Oracle | `USERS` (unquoted folds up) |
| MySQL | `Users` (preserved) |
| SQLite | `Users` (preserved) |

Quoted identifiers (`"Users"`, `` `Users` ``) are preserved verbatim, including
mixed case and dots.

Multiple `-ddl` files are applied in flag order. Duplicate `CREATE TABLE` for
the same qualified name is an error (merge semantics belong to migrations,
`0.5.x`).

## Generated output contract

Two files at most: `schema.go`, and `rows.go` when `-rows` is set (`0.3.2`+).

```go
// Code generated by squill-gen. DO NOT EDIT.

package dbschema

import (
    "encoding/json"
    "time"

    "github.com/denisaditya0/squill"
)

// Native SQL types without a Go mapping are declared as byte-slice aliases.
type Ltree []byte

var Users = squill.NewTable("users")

var (
    UsersID        = squill.NewField[int64](Users, "id")
    UsersEmail     = squill.NewField[string](Users, "email")
    UsersCreatedAt = squill.NewField[time.Time](Users, "created_at")
    UsersMeta      = squill.NewField[json.RawMessage](Users, "meta")
    UsersDocPath   = squill.NewField[Ltree](Users, "doc_path")
)
```

Rules:

- First line must match Go's generated-code convention
  (`^// Code generated .* DO NOT EDIT\.$`) so linters and `go/format`
  tooling recognize it. No timestamps, versions, server names or DSNs.
- Formatting via `go/format`; a file that `gofmt` would change is a generator
  bug, not a user problem.
- Tables are emitted in sorted name order; columns in source ordinal order;
  aliases sorted by name.
- Go names: snake_case → CamelCase with a fixed initialism list
  (`id`→`ID`, `url`→`URL`, `api`→`API`, `sql`→`SQL`, `uuid`→`UUID`, ...);
  segments are lower-cased before titling, so source casing does not leak in.
  A leading digit gets a `T` prefix.
- Collisions are errors, never suffixes or guesswork: two columns mapping to
  the same Go identifier, a table var colliding with another table var, or an
  alias colliding with any generated identifier all fail with both source
  names in the message.
- Multiple namespaces prefix table vars (`PublicUsers` / `AuditUsers`) and
  always qualify with `InSchema`. A single namespace omits `InSchema` when it
  is the dialect default (`public`, `main`), and always omits it for MySQL and
  Oracle, where the database/schema name is environment-specific.
- `schema.go` imports only `squill` plus `time`, `encoding/json` or
  `database/sql` when the mapped types need them. Unused imports are a
  generator bug.
- No build tags, no `init()`, no `func` bodies. Generated files contain data
  declarations only.
- `gen.WriteFiles` (used by `Run` and the CLI) writes atomically (temp file +
  rename), refuses to overwrite a file without the
  `// Code generated by squill-gen. DO NOT EDIT.` header, and removes a stale
  generated `rows.go` when `-rows` is no longer set.

### Row structs (`rows.go`)

With `-rows`, a second file carries one struct per table for
`exec.StructScan`:

```go
// UsersRow is a row of "public.users".
type UsersRow struct {
    ID          int64           `db:"id"`
    DisplayName *string         `db:"display_name"`
    CreatedAt   time.Time       `db:"created_at"`
    Meta        json.RawMessage `db:"meta"`
}
```

```go
users, err := exec.StructAll[UsersRow](ctx, db,
    squill.Select(Users.ID, Users.DisplayName, Users.CreatedAt, Users.Meta))
```

Rules:

- Struct name is the table's Go name plus `-row-suffix` (default `Row`):
  `UsersRow`, or `AuditOrdersRow` when multiple namespaces are rendered. There
  is **no singularization** - `status` would become `Statu`, so naming stays
  mechanical and predictable; an override file can arrive later.
- Fields drop the table prefix (`ID`, `Email`) and carry `db:"<column>"`, the
  contract `exec.StructScan` matches (`exec/scan.go`): unknown columns are an
  error there, so tags must stay exact.
- Fields follow column order; nullable columns use the `-null-style` rendering
  (`*T` default, `sql.Null[T]` with `-null-style sql`). Slices, `json.RawMessage`
  and aliases stay bare.
- A struct name colliding with any generated identifier (for example a table
  literally named `users_row` when `users` also exists) is an error, not a
  rename.
- A column name containing a backtick falls back to an interpreted tag literal
  so the tag remains valid Go.
- `rows.go` imports only `time`, `encoding/json` and/or `database/sql`; it
  never imports `squill` and reuses aliases declared in `schema.go`.

## Type mapping

Mapping data lives in **`catalog/codegen/<dialect>.json`** - not in
`catalog/types/`, because `internal/catalog.LoadTypes` validates every file in
that directory against the harvest snapshot schema and would reject mapping
entries. `internal/catalog.LoadCodegenMaps` validates the new directory
(known dialect, non-empty entries, no duplicate SQL names, no unexpected
imports) and `cmd/catalog` reports it.

```json
{
  "dialect": "postgresql",
  "default": "alias",
  "types": [
    { "sql": "bigint", "go": "int64" },
    { "sql": "integer", "go": "int32" },
    { "sql": "text", "go": "string" },
    { "sql": "numeric", "go": "string" },
    { "sql": "timestamptz", "go": "time.Time", "imports": ["time"] },
    { "sql": "jsonb", "go": "json.RawMessage", "imports": ["encoding/json"] },
    { "sql": "text[]", "go": "[]string" }
  ]
}
```

- `go` values are validated against a strict type-expression grammar (qualified
  identifiers, `[]`/`*` prefixes, one generic argument; no spaces, backticks or
  semicolons). A tampered map cannot inject declarations, and `cmd/catalog`
  validates with the same parser the generator uses.
- Lookup is by normalized type text (lowercased, whitespace collapsed,
  parenthesized suffix dropped): `numeric(12,2)` resolves through the
  `numeric` entry, `TIMESTAMP(6) WITH TIME ZONE` through
  `timestamp with time zone`.
- `default` is `alias` (unnamed types become a declared `[]byte` alias) or
  `bytes` (plain `[]byte`). Anything else is a validation error.
- `imports` may only name `time`, `encoding/json` or `database/sql`; the
  validator rejects others so generated files cannot acquire surprise
  dependencies.
- Exact numeric/decimal map to **`string`** by default. `float64` is lossless
  only by accident and is forbidden; an explicit `-floats` opt-in can arrive
  later with a warning.
- Unknown types are **not** typed as `squill.NativeType`: that returns a
  `Type` value, not a Go type, so it cannot be a `Field[T]` type argument. The
  fallback is a generated named byte-slice alias (`type Ltree []byte`) used as
  `NewField[Ltree]`, plus a stderr warning. `-strict` makes it an error.
  `squill.NativeType("ltree")` remains available for casts. Never a silent
  `string`.
- Nullable columns: `pointer` style → `*T`; slices, `json.RawMessage` and
  aliases are already nil-able and stay bare. `sql` style → `sql.Null[T]` and
  adds the `database/sql` import.
- Arrays of mapped elements → `[]T` up to three dimensions, otherwise the
  element falls back to an alias (`text[]` → `[]string`, `ltree[]` → `[]Ltree`).
- Domain/`ENUM`/range types are aliases; first-class support is a later slice.

## Testing the live path (L0-L3)

Four layers; only the last needs a driver, and it never enters the repo.

| Layer | Proves | Where it runs | Dependencies |
|---|---|---|---|
| **L0** fake `database/sql` driver | `-dsn` code path: query order, text scans, filters, cancellation, cleanup, no-secret errors | `go test ./...` (CI) | stdlib only |
| **L1** contract fixtures | vendor row shapes match what real servers returned | `go test ./...` (CI) | committed `testdata/introspect/*` |
| **L2** docker + vendor CLI | real catalogs, real types, end-to-end `harvest`→`-json`→goldens | separate `workflow_dispatch`/nightly job | docker + `psql`/`mysql`/`sqlite3` (no Go driver) |
| **L3** real driver parity | does *driver choice* change generated code? (expected: no) | local only, `scripts/livecheck.ps1` | driver linked in a temp module |

L0 reuses the pattern already proven in `exec/exec_test.go` (a stdlib-only
fake driver registered with `sql.Register`) and extracts it to
`internal/fakedriver`, a programmable responder shared by `exec` and codegen
tests. Because every introspection scan is text-only, the fake is faithful by
construction.

L1 fixtures are recorded once from a real server and reviewed like code, the
same discipline as the version-stamped snapshots in
[`catalog/SOURCES.md`](../catalog/SOURCES.md).

Beyond L0-L3, the repository's own examples are executable tests *and* site
content: `internal/codegen/example_test.go` holds `Example...` functions with
asserted `// Output:` blocks, and `internal/site` publishes them under
"Package `codegen`" on the generated `examples.html` (see `exampleSources` in
`internal/site/examples.go`). A snippet shown on the Pages site is therefore
guaranteed to compile and produce exactly what it prints - there is no
hand-copied documentation to drift.

L2 runs the real pipeline with no Go driver at all:

```sh
docker run -d --name pg -e POSTGRES_PASSWORD=x postgres:16
go run ./cmd/squill-gen harvest -dialect postgresql -schema public > introspect.sql
docker exec -i pg psql -U postgres -At < introspect.sql > schema.json
go run ./cmd/squill-gen -json schema.json -pkg dbschema -out /tmp/out
diff -r /tmp/out testdata/golden/pg
```

L3 materializes a throwaway module in the temp directory, so nothing with a
driver can be committed by accident and driver versions can be pinned per run:

```powershell
# scripts/livecheck.ps1 -Driver pgx -Version v5.7.1 -Dialect postgresql
# writes $env:TEMP\squill-livecheck\{go.mod,main.go} with
#   require github.com/denisaditya0/squill v0.0.0
#   replace github.com/denisaditya0/squill => <repo>
# then `go run .` against $env:SQUILL_DSN
```

Assertions per L3 run: output byte-identical to the L2 result; read-only
session statement accepted; no DSN or password substring in any error; open
connections back to zero; deadline honored. Driver pairs to check:
`pgx` vs `lib/pq`, `go-ora` vs `godror`, `modernc.org/sqlite` (first, cheapest,
no cgo). Results are recorded in release notes the way `0.2.4`-`0.2.8` record
"verified against PostgreSQL 16, MySQL 8.4, SQLite 3.40, Oracle 23ai/11g".

Fuzz targets (L0/L1 support, seeded and run in CI): `FuzzParseDDL` (never
panics; a successful parse is valid and deterministic; errors carry a position),
`FuzzParseSchemaJSON` and `FuzzParseHarvest` (never panic; bad shapes are
errors). A 5s `-fuzz` pass on DDL executed ~79k inputs without a failure.

## Slices

Each slice is independently useful and green under the existing
definition of done (`gofmt`, `go vet`, `go test`, `go run ./cmd/catalog`,
README matrix sync).

| Version | Scope | Proof it works |
|---|---|---|
| `0.3.0` | **shipped** - `internal/codegen` model + generator, `-json` (v1) → `schema.go`, `catalog/codegen/<dialect>.json` maps for all 5 dialects, alias fallback, `-strict`, name/filter rules, `catalog` validation | golden output, regenerate-twice-diff-empty, `go/format` idempotence, `go build` of generated code in a temp module, per-case error tests |
| `0.3.1` | **implemented** - PostgreSQL `-ddl` parser (positioned lexer, allowlist, fail-closed diagnostics, `ALTER ... ADD COLUMN`, `MergeSchemas` for multiple files) | DDL fixture generates the identical `schema.go` as the JSON pipeline; one error test per rejected form; CLI equivalence test |
| `0.3.2` | **implemented** - `rows.go`: one struct per table, `db:"column"` tags, pointer/`sql.Null[T]` nullable fields, `-row-suffix` (no singularization) | golden `rows.go`; compile+run test reflects every tag; CLI tests for suffix/null-style and collision failure |
| `0.3.3` | **implemented** - `harvest` (PostgreSQL): schema-scoped read-only SQL emitting a `squill-harvest/1` row stream, plus TSV parsing/auto-detection in `-json` | harvest TSV fixture generates the identical `schema.go` as the JSON/DDL fixtures; L2 `Codegen live` workflow (psql → `-json` → golden diff) |
| `0.3.4` | **implemented** - public `squill/gen` with frozen `Config`; `Introspect`/`Run` through `database/sql` (`env:`/`file:` DSNs, read-only session, 30s default, one connection, driver hint); `internal/fakedriver` for L0 tests; `scripts/livecheck.ps1` | L0 tests cover the live path end to end; L3 parity run: `pgx` and `lib/pq` generated byte-identical files against PostgreSQL 16.16; literal DSN rejected and no secret in errors |
| `0.3.5` | **released** - `harvest` for MySQL, SQLite and Oracle 12c/11g (`information_schema`, `pragma_table_info`, `all_tab_columns`), dialect-aware `-schema` filtering, client invocations documented; SQLite PK NOT NULL quirk fixed | SQL-shape tests per dialect; live parity: sqlite3 and MySQL 8.4 output generates identical code to the hand-written fixtures; per-dialect TSV fixtures for Oracle |
| `0.3.6` | **released** - `-ddl` for MySQL, SQLite and Oracle 12c/11g: backticks, `AUTO_INCREMENT`/`AUTOINCREMENT`, inline keys and `ON UPDATE`, MySQL table options, `WITHOUT ROWID`/`STRICT`, Oracle `ENABLE`/`USING INDEX`/physical options, `USE` for MySQL, qualified-name requirement; read-only Oracle live check | each dialect's DDL fixture generates the same code as its harvest TSV; Oracle 26ai SYS.OBJ$ fixture captured via sqlplus |
| `0.3.7` | **released** - hardening: `FuzzParseDDL`/`FuzzParseSchemaJSON`/`FuzzParseHarvest`, DSN redaction in driver errors, `Codegen live` workflow for PostgreSQL/MySQL/SQLite, generated Pages codegen section | fuzz runs (79k+ execs on DDL, no panic), redaction test, site test for the codegen section |
| `0.3.8` | **implemented** - post-audit codegen hardening: harvest header/literal injection fixes, Go type-expression validation, Oracle read-only transaction, atomic ownership-checked writes, DSN file/caps/redaction, tag quoting, O(n²) removals, wide-catalog benchmarks | regression tests per fix; `go test ./gen -bench .`; see [`audit-0.3.7.md`](audit-0.3.7.md) |

Approval gates are unchanged: every tag needs explicit approval. `0.3.4`
already carries the public-API promotion; future `gen.Config` changes are
breaking and need the same sign-off.

## Open questions

1. **Singularization for row structs** - resolved for `0.3.2`: mechanical
   `<TableVar>Row` naming, no singularization (a `-s` strip turns `status` into
   `Statu`). An explicit override file remains a possible later addition.
2. **Numeric as `string`** - correct but ergonomically blunt. A `decimal`
   helper type would need core support; defer unless users ask.
3. **Multiple packages / multiple schemas in one run** - v1 emits one package
   per run. Better than guessing later.
4. **Indexes** - read now, ignored; first consumer is the `0.6.0` advisor.
5. **`-format tsv` for Oracle 11g** - pipe-delimited with a strict
   no-tabs-in-identifiers rule; revisit if 11g matters enough to justify a
   tiny quoting scheme.
