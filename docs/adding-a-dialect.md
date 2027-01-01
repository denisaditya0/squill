# Adding a dialect

This walks through adding a database the way `squill` expects, using
**SQL Server** (`mssql`) as the example: a dialect whose placeholder, quoting,
pagination and several feature levels differ from the built-ins.

## Mental model

A dialect is data + a few pure functions. It never changes the AST:

- `featureSupport[id][feature]` in `features.go` — the single source of truth
  for capabilities (`SupportNative`, `SupportEmulated`, `SupportNone`).
- `quote(ident)` — identifier quoting.
- `placeholder(n)` — bind marker for the n-th argument (1-based).
- `paginate(stmt, limit, offset)` — applies pagination to an already rendered
  statement (this is the only hook that may wrap/prepend/append SQL).
- `name` - shown in `SupportMatrix()`, `docs/dialect-support.md`, `UnsupportedError`.

Nodes stay dialect-neutral and consult the matrix via `c.d.Supports(f)` /
`c.d.Support(f)`. If a node needs special syntax for one dialect, prefer
encoding it as a `Feature` (native/emulated) over a name check.

## Worked example: SQL Server

### 1. Decide the matrix row first

| Feature | SQL Server | Why |
|---|---|---|
| `FeatureILike` | `SupportEmulated` | no ILIKE; `LOWER(a) LIKE LOWER(b)` |
| `FeatureReturning` | `SupportNone` | uses `OUTPUT`, not `RETURNING` (don't fake it) |
| `FeatureNullsOrdering` | `SupportEmulated` | no `NULLS FIRST/LAST`; leading `CASE WHEN x IS NULL THEN 1 ELSE 0 END` sort key |
| `FeatureOffsetOnly` | `SupportEmulated` | no bare `OFFSET`; pin `LIMIT` to the max uint64 / `-1`, or wrap in a `ROWNUM` subquery. `SupportNone` fails closed at `ToSQL` instead of emitting an `OFFSET` the server rejects. |
| `FeatureRightJoin` | `SupportNative` | yes |
| `FeatureFullJoin` | `SupportNative` | yes |
| `FeatureTableAliasAS` | `SupportNative` | `FROM t AS a` valid |
| `FeatureRecursiveKW` | `SupportEmulated` | T-SQL has no `RECURSIVE` keyword (omit it) |

The matrix is where these decisions are recorded and reviewed. If a feature
is `SupportNone`, make sure the node actually returns `UnsupportedError`; the
behavior test will verify it. If a feature is `SupportEmulated`, you must add
the emulation branch to the node AND a matching expectation in
`TestSupportLevelsMatchBehavior`.

### 2. Register the dialect

In `features.go`:

```go
const idMSSQL dialectID = "mssql"

// inside featureSupport: complete row for every AllFeatures entry

// BuiltinDialects(): append the new dialect
```

In `dialect.go` (or a new `dialect_mssql.go` once this grows):

```go
func quoteBracket(s string) string {
    return "[" + strings.ReplaceAll(s, "]", "]]") + "]"
}

func pagMSSQL(stmt string, limit, offset *uint64) (string, error) {
    // T-SQL requires ORDER BY for OFFSET/FETCH. If the statement has neither,
    // fail loudly instead of emitting invalid SQL.
    if !strings.Contains(stmt, " ORDER BY ") {
        return "", errors.New("squill: sqlserver pagination requires ORDER BY")
    }
    // OFFSET <n> ROWS / FETCH NEXT <m> ROWS ONLY
    ...
}

var MSSQL Dialect = &dialect{
    id:          idMSSQL,
    name:        "sqlserver",
    quote:       quoteBracket,
    placeholder: func(n int) string { return fmt.Sprintf("@p%d", n) },
    paginate:    pagMSSQL,
}
```

Notes:
- `paginate` sees the finished statement string. It can wrap it (Oracle 11g)
  or append clauses. If a dialect needs to inspect structure (like SQL Server's
  `ORDER BY` requirement), returning an error is acceptable; a structured
  pagination hook is a future refactor if more dialects need it.
- Placeholders: `?` works in some drivers, but named positional `@pN` matches
  the T-SQL ecosystem and keeps numbering consistent.

### 3. Thin subpackage

Create `mssql/mssql.go` mirroring `pg/pg.go`:

```go
package mssql

import "github.com/denisaditya0/squill"

var Default = squill.New(squill.MSSQL)

func Select(cols ...any) *squill.SelectBuilder        { return Default.Select(cols...) }
// ... SelectFrom, InsertInto, Update, DeleteFrom, Union, UnionAll, With, WithRecursive, RawSQL
```

### 4. Tests (required)

Add the dialect to the shared test matrices; individual cases then run
automatically:

- `squill_test.go` → `factories()`
- `TestPaginationPerDialect` → limit-only / offset-only rows
- `features_internal_test.go` → add `idMSSQL` to `ids` and every cell
- `features_test.go` → `BuiltinDialects()` drives the behavior test
- `rawsql_test.go` → add a placeholder rewrite case (e.g. `@p1/@p2`)

Also verify `Supports` semantics: only `SupportNative` counts as `Supports == true`;
emulated features must still render successfully.

## Optional capability interfaces (fail-closed)

The `Dialect` interface itself is mandatory: `Name`, `Quote`, `Placeholder`,
`Support`, `Supports`, `CompilePagination`, `RenderType`, `IdentityStyle`,
`UpsertStyle`, `StringAggStyle`. A custom dialect must implement `RenderType`
for every logical `Type` it accepts; unmapped pairs return `*UnsupportedError`.

Everything else is an optional interface implemented by `*dialect`; a custom
dialect that omits one is treated as **unsupported** (never guessed):

| Interface | Unlocks | If omitted |
|---|---|---|
| `tiesPaginator` | `CompilePaginationTies` (`FETCH ... WITH TIES`) | `FeatureFetchWithTies` fails closed |
| `lockOfStyler` | `FOR UPDATE OF` target form (tables vs columns) | `FeatureLockOf` fails closed |
| `intervalStyler` | `INTERVAL '1' DAY` vs `INTERVAL 1 DAY` | range-interval frames/literals fail closed |
| `jsonAggNamer` | `JSON_AGG` / `JSON_ARRAYAGG` / `json_group_array` | `FeatureJSONAgg` fails closed |
| `bitXorNamer` | bitwise XOR operator (`#` / `^`) | `FeatureBitwiseXor` fails closed |
| `alterStyler` | `ALTER COLUMN` / `MODIFY COLUMN` / `MODIFY (...)` forms | ALTER column actions fail closed |
| `tempTabler` | `TEMPORARY` / `GLOBAL TEMPORARY` | temporary tables fail closed |
| `generatedColumnStyler` | generated column `STORED` vs `VIRTUAL` | `FeatureGeneratedColumn` fails closed |
| `indexUsingPlacer` | placement of `USING method` in `CREATE INDEX` | `FeatureIndexUsing` fails closed |
| `sequenceValueStyler` | `nextval('s')` vs `s.NEXTVAL` | `FeatureSequenceValues` fails closed |
| `cycleClauser` | whether `CYCLE` requires `USING path` | `FeatureCTECycleUsing` fails closed |
| `cascadeStyler` | `CASCADE` / `RESTRICT` / `CASCADE CONSTRAINTS` keywords | `FeatureDropTableCascade` fails closed |

Document new optional hooks here and in the reference when you add one; extend
`TestSupportLevelsMatchBehavior` so every `SupportNative`/`SupportEmulated`/
`SupportNone` cell is actually rendered or rejected by the node.

### 5. Regenerate docs

- `SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync .` (rewrites the
  generated matrix in `docs/dialect-support.md`)
- `docs/index.html` / `docs/catalog.html` are no longer committed — the Pages
  workflow runs `cmd/site` on every push to `main` and deploys `_site/`
  (`index.html`, `catalog.html`, `coverage.html`, `coverage.txt`), built from
  `features.go`, `catalog/` and `coverage.out`.
- `docs/reference.md`: mention dialect-specific notes (if any)

## Custom dialects without editing the repo

`NewDialect(name)` builds a `Dialect` from configuration when you do not want to
add a built-in:

```go
d, err := squill.NewDialect("mssqllike").
    Quote(func(s string) string { return "[" + strings.ReplaceAll(s, "]", "]]") + "]" }).
    Placeholder(func(n int) string { return fmt.Sprintf("@p%d", n) }).
    Pagination(func(stmt string, limit, offset *uint64) (string, error) { /* LIMIT/OFFSET */ }).
    Features(featureMap).   // one cell per squill.AllFeatures
    Types(typeMap).         // logical Type -> SQL type name (may contain %d)
    Build()
```

Required: `Quote`, `Placeholder`, `Pagination`, `Features` (complete; unknown
features rejected) — `Build` fails with the missing cells listed.

Optional setters mirror the built-in capability hooks. See
[`handoff-dialect-authoring.md`](../handoff-dialect-authoring.md) for the
complete list and rationale; `AGENTS.md` also documents the ground rules.

`DeriveDialect(base)` inherits every base hook (ties pagination, budgets,
regex style, null-safe equality, literal spellings and the base family used by
owned helpers) and can override any setter, not only `Functions`. `Name` renames
the copy for errors and diagnostics without changing the family; see
[`handoff-dialect-authoring.md`](../handoff-dialect-authoring.md) for the
recommended MariaDB-from-MySQL pattern.

## Decision flow

```mermaid
flowchart TD
    A[Add dialect] --> B[Declare every Feature in AllFeatures]
    B --> C{For each feature}
    C --> D[Native: truly supported]
    C --> E[Emulated: only if core emulation exists]
    C --> F[None: unsupported/unknown = safe default]
    A --> G[Set quote/placeholder/paginate/hooks]
    A --> H{Need SemanticFunc ids?}
    H -- No --> I[No function cells needed<br/>Func T still works]
    H -- Yes --> J[Provide .Functions cells]
    J --> K[Missing/None cell => unsupported]
```

## Checklist

- [ ] `dialectID` + complete `featureSupport` row (test enforces completeness)
- [ ] `quote`, `placeholder`, `paginate`; placeholder numbering 1-based
- [ ] `RenderType` mapping for every logical `Type` you accept (unmapped = unsupported)
- [ ] optional capability interfaces implemented or deliberately omitted (fail closed)
- [ ] `BuiltinDialects()` includes it in a sensible order
- [ ] subpackage wrapper with `Default` + `RawSQL`
- [ ] added to every test matrix; pagination cases added
- [ ] Support matrix regenerated (`docs/dialect-support.md`); site table + reference updated
- [ ] `gofmt -l .`, `go vet ./...`, `go test ./... -count=1`
