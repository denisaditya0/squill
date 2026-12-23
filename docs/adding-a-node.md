# Adding a statement or expression node

Walkthrough for adding something new to the SQL surface: a statement builder
(e.g. `CREATE TABLE`), a clause, or an expression/predicate. Copy the matching
skeleton from [`docs/templates/`](templates/).

## Rules that apply to every node

1. **Root package only.** Nodes use unexported `ctx` and `Expr.writeSQL(*ctx)`;
   they must live in `squill`. External packages compose nodes via `Raw`,
   `RawSQL`, builders and the public API.
2. **Never build SQL with `fmt.Sprintf`.** Use:
   - `c.write("...")` / `c.writeByte('x')` for fixed SQL keywords/punctuation
   - `c.ident(name)` for identifiers (tables, columns, aliases, CTE names)
   - `c.bind(v)` for values (adds the dialect placeholder to the buffer and
     appends the value to args); or render a `bindVal{v}` node
   - `c.fail(err)` for misuse (e.g. `INSERT` with no rows)
   - `c.unsupported(feature)` for declared-but-unsupported dialect features
   - `c.unqualified = true` only in contexts like `RETURNING` where qualified
     columns are rejected by some dialects (restore it afterwards)
3. **Pagination** goes through `c.writePaginated(limit, offset, writeCore)`.
   Never append `LIMIT` yourself; the dialect owns pagination. The temporary
   buffer keeps placeholder numbering continuous when the query is nested.
4. **Dialect decisions** go through `features.go` (see AGENTS.md playbook).
   Do not switch on `c.d.Name()`.
5. **Builder shape**: struct with `db *DB`, chainable methods returning the
   receiver, `ToSQL() (string, []any, error)` calling `render(b.db.d, b)`,
   `writeSQL(c *ctx)`. Add a `DB` factory method (`func (db *DB) CreateTable(...)`).
6. **Statement vs expression**: top-level builders get `ToSQL()` (they satisfy
   `squill.Statement`). Expressions only implement `writeSQL(*ctx)`. Add the
   compile assertion `var _ Statement = (*XBuilder)(nil)` in `statement.go`.
7. **Options**: if a node has dialect-sensitive syntax, add a `Feature` cell
   for every dialect and a behavior test case.

## Example A — statement: `CREATE TABLE`

New file `create.go` in the root package (skeleton: `templates/node.go.txt`):

```go
type CreateTableBuilder struct {
    db          *DB
    table       string
    ifNotExists bool
    columns     []columnDef
}

type columnDef struct {
    name       string
    typ        string // SQL type text, e.g. "VARCHAR(50)"
    notNull    bool
    primaryKey bool
}

type ColumnBuilder struct {
    b *CreateTableBuilder
    c *columnDef
}

func (db *DB) CreateTable(name string) *CreateTableBuilder {
    return &CreateTableBuilder{db: db, table: name}
}

func (b *CreateTableBuilder) IfNotExists() *CreateTableBuilder { b.ifNotExists = true; return b }

func (b *CreateTableBuilder) Column(name, sqlType string) *ColumnBuilder {
    b.columns = append(b.columns, columnDef{name: name, typ: sqlType})
    return &ColumnBuilder{b: b, c: &b.columns[len(b.columns)-1]}
}

func (cb *ColumnBuilder) NotNull() *ColumnBuilder    { cb.c.notNull = true; return cb }
func (cb *ColumnBuilder) PrimaryKey() *ColumnBuilder { cb.c.primaryKey = true; return cb }

func (b *CreateTableBuilder) ToSQL() (string, []any, error) { return render(b.db.d, b) }

func (b *CreateTableBuilder) writeSQL(c *ctx) {
    c.write("CREATE TABLE ")
    if b.ifNotExists {
        // only if you add FeatureIfNotExists to features.go:
        // if !c.d.Supports(FeatureIfNotExists) { c.unsupported(FeatureIfNotExists); return }
        c.write("IF NOT EXISTS ")
    }
    c.ident(b.table)
    c.write(" (")
    for i, col := range b.columns {
        if i > 0 { c.write(", ") }
        c.ident(col.name)
        c.writeByte(' ')
        c.write(col.typ) // type names are code-level constants; validate if dynamic
        if col.notNull { c.write(" NOT NULL") }
        if col.primaryKey { c.write(" PRIMARY KEY") }
    }
    c.writeByte(')')
}
```

Add a subpackage shortcut only if useful (`pg.CreateTable(...)`).

Tests (skeleton `templates/node_test.go.txt`): expected SQL for every dialect
(quoting differences matter), `CreateTable` with zero columns/errors if you
define that rule, and a `UnsupportedError` case when you introduce a flag.

## Example B — expression: `CASE`

New file `case.go`:

```go
type caseBuilder struct {
    operand Expr
    whens   []whenClause
    elseVal Expr
}
type whenClause struct{ cond, result Expr }

func Case(operand any) *caseBuilder // operand may be nil (searched CASE)
func (c *caseBuilder) When(cond, result any) *caseBuilder
func (c *caseBuilder) Else(v any) *caseBuilder
func (c *caseBuilder) writeSQL(ctx *ctx) { ... }
```

The planned `Value[T]` wrapper (functions/aggregates brainstorm) will let a
CASE result be compared (`Case(...).When(...).Else(...).Eq(x)`) via
`Value[T]`; pure conditions can already be passed to `Where`/`Having`.

## Tests to add

- Per-dialect expected SQL (loop `squill.BuiltinDialects()`), at least one
  dialect using different quoting/placeholders.
- Placeholder continuity when the node is nested (e.g. inside `Exists` / `IN`).
- Errors: misuse (`c.fail`) and unsupported features (`*UnsupportedError`).
- If a feature flag was added: a `TestSupportLevelsMatchBehavior` case.

## Docs to update

- `docs/reference.md` — add under Statements / Clauses / Expressions with status.
- `docs/reference.md` - the node's row/section; `README.md` only if notable.
- Pages pills/backlog/matrix are generated automatically on push from
  `catalog/constructs.json` + `features.go` (no HTML edits).
- If a feature flag changed: regenerate README matrix
  (`SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync .`).

## Checklist

- [ ] new file in root `squill`; struct + `DB` factory + `ToSQL` + `writeSQL`
- [ ] uses `c.write/ident/bind/fail/unsupported`; no `fmt.Sprintf` SQL
- [ ] dialect differences expressed through `features.go` (and tested)
- [ ] `Statement` assertion added for top-level builders
- [ ] per-dialect tests + error tests pass
- [ ] `docs/reference.md` (and the support/function pages or site if user-facing) updated
- [ ] `gofmt -l .`, `go vet ./...`, `go test ./... -count=1`
