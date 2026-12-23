# squill

[![CI](https://github.com/denisaditya0/squill/actions/workflows/ci.yml/badge.svg)](https://github.com/denisaditya0/squill/actions/workflows/ci.yml)
[![Docs](https://img.shields.io/badge/docs-denisaditya0.github.io%2Fsquill-blue)](https://denisaditya0.github.io/squill/)
[![pkg.go.dev](https://pkg.go.dev/badge/github.com/denisaditya0/squill.svg)](https://pkg.go.dev/github.com/denisaditya0/squill)
[![Go Report Card](https://goreportcard.com/badge/github.com/denisaditya0/squill)](https://goreportcard.com/report/github.com/denisaditya0/squill)
[![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE)

**Dialect-first SQL query builder for Go. Not an ORM.**

`squill` builds SQL from composable expression nodes. The target database is
pinned when you create the factory (`pg.Default`, `mysql.Default`,
`sqlite.Default`, `oracle.Default`, `oracle.V11`, or `squill.New(dialect)`), and
rendering happens once, top-down — so nested queries and CTEs number
placeholders correctly. The result is a plain `(sql, args)` pair for
`database/sql` or any driver.

```go
import (
	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

var (
	Users = squill.T("users")
	ID    = squill.NewField[int64](Users, "id")
	Name  = squill.NewField[string](Users, "name")
	Email = squill.NewField[string](Users, "email")
)

q := pg.Select(ID, Name).
	From(Users).
	Where(Email.ILike("%bob%")).
	OrderBy(squill.Desc(ID).NullsLast()).
	Limit(10).Offset(20)

sql, args, err := q.ToSQL()
// SELECT "users"."id", "users"."name" FROM "users"
// WHERE "users"."email" ILIKE $1 ORDER BY "users"."id" DESC NULLS LAST
// LIMIT 10 OFFSET 20      args: ["%bob%"]
```

The same query through `mysql.Default`, `sqlite.Default`, `oracle.Default`, or
`oracle.V11` renders that dialect's quoting, placeholders and pagination.

## Highlights

- **Function matrix + derived dialects** — the call site states *what* a
  function means; the dialect's cell decides *how* it renders. Register missing
  data (e.g. `GREATEST`) on your own dialect instance with
  `DeriveDialect(...).Functions(...)`, call it with `SemanticFunc[T]`, and
  mixed-factory nesting fails closed. Flow, rules and samples:
  [`docs/function-matrix.md`](docs/function-matrix.md).

```mermaid
flowchart LR
    q["squill.Least(a, b) · SemanticFunc(fn, args)"] --> r{"resolveFunctionCell(dialect, fn)"}
    r -- "own .Functions cells" --> n["native: NAME(args...), values bound"]
    r -- "inherited base / built-in row" --> n
    r -- "fallback" --> f["portable: standard name<br/>semantic / unknown: fail closed"]
```

- **Dialect helpers are owned** — `pg.*`/`mysql.*`/`sqlite.*`/`oracle.*` helpers
  fail closed with `*DialectMismatchError` through another factory:
  [`docs/dialect-ownership.md`](docs/dialect-ownership.md).
- **Literal SQL, opt-in** — `stmt.ToRawSQL()` inlines bound values as
  dialect-correct literals for text-only transports, logging and replay; it
  fails closed per value kind and never replaces `ToSQL()` for execution.
- **Typed fields, upserts, CTEs, window functions, DDL, sequences, schemas** —
  full public surface and emulation notes:
  [`docs/reference.md`](docs/reference.md).
- **`squill/exec`** — transactions, savepoints, batching, struct scanning (see
  below).
- **Codegen** — generate tables/rows from JSON schema, DDL, harvest snapshots or
  a live DSN: [`docs/codegen.md`](docs/codegen.md).

## Dialect support matrix

The per-feature matrix (100+ features × PostgreSQL, MySQL, SQLite, Oracle 12c+,
Oracle 11g) lives in [`docs/dialect-support.md`](docs/dialect-support.md); the
Pages site renders the same data straight from `features.go`. Levels: `native`
= emitted as-is, `emulated` = deterministic core rewrite, `unsupported` =
`*UnsupportedError` (fail closed).

## Docs

| Page | What's inside |
|---|---|
| [`docs/reference.md`](docs/reference.md) | public surface map: statements → clauses → expressions → functions; emulation notes |
| [`docs/function-matrix.md`](docs/function-matrix.md) | function matrix, `NewDialect`/`DeriveDialect` cells, `SemanticFunc[T]`, ownership + mixing rules |
| [`docs/dialect-support.md`](docs/dialect-support.md) | generated per-feature support matrix |
| [`docs/dialect-ownership.md`](docs/dialect-ownership.md) | dialect-only helper ownership policy and error contract |
| [`docs/security.md`](docs/security.md) | trust boundaries, literal/identifier sinks, review checklist |
| [`docs/roadmap.md`](docs/roadmap.md) · [`CHANGELOG.md`](CHANGELOG.md) | ordered plan, candidate specs, release history |
| [`docs/codegen.md`](docs/codegen.md) · [`docs/adding-a-dialect.md`](docs/adding-a-dialect.md) · [`docs/adding-a-node.md`](docs/adding-a-node.md) | extension guides |
| [Pages site](https://denisaditya0.github.io/squill/) | [catalog](https://denisaditya0.github.io/squill/catalog.html) · [functions](https://denisaditya0.github.io/squill/functions.html) · [examples](https://denisaditya0.github.io/squill/examples.html) · [coverage](https://denisaditya0.github.io/squill/coverage.html) — auto-generated by `cmd/site`; no generated HTML is committed |

Contributor/agent ground rules: [`AGENTS.md`](AGENTS.md). Candidate handoff
specs live in [`docs/handoff-*.md`](docs/roadmap.md).

## Layout

- core `squill` - AST, builders (`Select`, `Insert`, `Update`, `Delete`, `Union`, `CTE`, DDL), dialects (`Postgres`, `MySQL`, `SQLite`, `Oracle12`, `Oracle11`), capability matrix (`features.go`)
- `squill/pg`, `squill/mysql`, `squill/sqlite`, `squill/oracle` - dialect-bound entry points and owned helpers (`oracle.Default`/`V12` = 12c+, `oracle.V11` = 11g ROWNUM pagination)
- `squill/exec` - optional `database/sql` execution, transactions, preparing, scanning and batching
- `squill/gen` + `cmd/squill-gen` - schema/row code generation; see [`docs/codegen.md`](docs/codegen.md)
- everything else (`catalog/`, `internal/*`, `cmd/*`, `scripts/`) - validation, Pages site, conformance and corpus tooling; see [`AGENTS.md`](AGENTS.md)

## Install

```sh
go get github.com/denisaditya0/squill@v0.4.4
```

Core has zero third-party dependencies; `squill/exec` and `squill/gen` use only
the standard library. Requires **Go 1.27+**.

## Executing statements and transactions (`squill/exec`)

Core stays pure `(sql, args)`. The optional `exec` package runs any
`squill.Statement` (`Select`/`Insert`/`Update`/`Delete`/`Union`/`RawSQL`) and
groups statements in transactions:

```go
err = exec.WithTx(ctx, db, func(tx *exec.Tx) error {
	if _, err := tx.Exec(ctx, pg.InsertInto(users).Columns("name").Values("bob")); err != nil {
		return err
	}
	return tx.Savepoint(ctx, "s1") // plus tx.RollbackTo(ctx, "s1")
})
```

Also available: `Exec`/`Query`/`QueryRow`, `Prepare`/`Stmt`, `StmtCache`,
`All`/`Fetch`/`QueryRowScan`, `StructScan[T]`/`StructAll[T]`/`StructOne[T]` (`db`
tags, embedded structs, NULL fields) and `ExecBatch`. Runners are `*sql.DB`,
`*sql.Conn`, `*sql.Tx` or the `Runner`/`RowQuerier` interfaces. Builders expose
`Clone()` for template reuse. See [`docs/reference.md`](docs/reference.md).

## Notes

- Typed fields: `squill.NewField[T](table, "col")` gives `Eq/Ne/Gt/Gte/Lt/Lte/In/NotIn/EqField/IsNull/IsNotNull/Like/ILike/InQuery` with `T`-checked values; see [`docs/reference.md`](docs/reference.md).
- `And`/`Or` drop `nil` args; an empty result makes `Where` disappear entirely.
- Values are always bound by default; `ToRawSQL()` is the explicit opt-in literal renderer (fail closed per value kind); `Raw("...", args...)` is the explicit raw-SQL escape hatch (`??` for a literal `?`; arg/placeholder mismatch is an error).
- Plain strings in projections / `From` / `Where` are raw SQL; values passed to `Insert.Values` / `Update.Set` are bound parameters.

## Roadmap

Catalog constructs: **230/230 implemented (100%)** across PostgreSQL, MySQL,
SQLite and Oracle 12c+/11g — see the live
[catalog page](https://denisaditya0.github.io/squill/catalog.html). Released
through `v0.4.4` (literal/raw SQL rendering `ToRawSQL`); `0.4.5` (derived
dialects, user-supplied function cells, factory-mixing errors) is implemented
on `main` awaiting release. Full history: [`CHANGELOG.md`](CHANGELOG.md);
ordered plan and candidate specs: [`docs/roadmap.md`](docs/roadmap.md).

Run `go test ./...` from this directory.
