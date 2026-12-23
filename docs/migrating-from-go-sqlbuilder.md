# Migrating from `go-sqlbuilder`

Status: ships in `0.3.10`. This is a guide for applications replacing
`go-sqlbuilder` with squill — **not** a guide for a breaking change in squill.
`0.4.0` is additive (parameter budgets, chunking, conformance, coverage); the
two builders' condition APIs stay source-compatible, so a port done with this
document does not need a second pass.

It is written for the common case: an application using `go-sqlbuilder`
builders for everyday SELECT/INSERT/UPDATE/DELETE that has also been leaning on
it as an interpolator.

Out of scope: recreating `go-sqlbuilder`'s `Struct`/map condition API, or its
flavor switching. squill deliberately does neither.

## 1. What maps to what

| `go-sqlbuilder` | squill |
|---|---|
| `sqlbuilder.NewSelectBuilder()` | `db.Select()` — a builder already bound to its dialect (`pg.Default`, `mysql.Default`, `sqlite.Default`, `oracle.Default`/`oracle.V11`, or `squill.New(d)`) |
| `.Select(a, b)` | `db.Select(a, b)` directly, or `db.Select().Columns(a, b)` when projections are added after construction — `nil` entries are skipped |
| `NewInsertBuilder().InsertInto("users").Cols("a","b").Values(...)` | `db.InsertInto(users).Columns("a", "b").Values(...)` |
| `NewUpdateBuilder().Update("users").Set("a", v)` | `db.Update(users).Set("a", v)` |
| `NewDeleteBuilder().DeleteFrom("users")` | `db.DeleteFrom(users)` |
| `.SQL("a + 1")` raw fragment | `squill.Raw("a + 1")` (fragment) or `db.RawSQL("...")` (whole statement) |
| `.From("users")` | `.From(users)` with `users := squill.T("users")` — a bare string is **raw SQL**, so use the `Table` and get quoting for free |
| `.Where(...)` | `.Where(...)` — a bare string is raw SQL; pass `Expr` values instead (§2) |
| `.GroupBy` / `.Having` / `.OrderBy` / `.Limit` / `.Offset` | same names; `Limit`/`Offset` take `uint64` and are inlined as literals, not bound |
| `.Build()` | `.ToSQL()` returns `(sql string, args []any, err error)` |
| `.BuildWithFlavor(f)` | build from the `*DB` already bound to `f`; one `*DB` per dialect. Retargeting a built statement is `0.5.x` |
| interpolating build | `stmt.ToRawSQL()` / `squill.ToRawSQL(stmt)` (`0.4.4`, security-gated); see §4 |
| `sqlbuilder.Eq{...}` / `Ne` / `Like` maps | `Field.Eq(v)`, `.Ne(v)`, `.Like(pat)`, `.Gte(v)`, combined with `squill.And(...)` / `squill.Or(...)` |
| `sqlbuilder.In("x", ...)` | `Field.In(vals...)`; an empty list renders `1 = 0` rather than invalid SQL |
| `sqlbuilder.NewStruct(new(User))` | `cmd/squill-gen -rows` emits `rows.go` (`db` tags) + `exec.StructScan[T]` / `StructAll[T]` |
| manual `?`/`$1` juggling | not needed; placeholders are numbered by the render context, including nested CTEs/subqueries |
| `sqlbuilder.Args` / manual arg slicing | not needed |

Two `...any` methods stay `...any` on purpose: `Select`/`From`/`GroupBy`/
`OrderBy` (projection and table lists, SQL-first ergonomics) and the DML
`Using`/`From` table lists. Only the *condition* methods are meant to take
expressions, and they already accept them today.

## 2. Write conditions as `Expr`, even though nothing forces you to

squill accepts a bare string in a condition position and renders it as raw SQL.
That is deliberate — it keeps `Raw`-style fragments terse — but a string built
from request input is an injection sink. The typed form costs nothing:

```go
// raw SQL: works, and is a string interpolation hole
q := db.Select(usersID).From(users).Where("deleted_at IS NULL")

// typed: no hole, nothing to escape — where most "string conditions"
// in a port should end up
usersDeletedAt := squill.NewField[time.Time](users, "deleted_at")
q := db.Select(usersID).From(users).Where(usersDeletedAt.IsNull())
```

`Raw` is the **last resort**, for predicates the typed layer does not model
(dialect-specific operators, JSONB paths). Almost every string condition has a
typed equivalent:

| raw string | typed |
|---|---|
| `"id = 7"` | `usersID.Eq(int64(7))` |
| `"id <> 7"` | `usersID.Ne(int64(7))` |
| `"deleted_at IS NULL"` | `usersDeletedAt.IsNull()` |
| `"deleted_at IS NOT NULL"` | `usersDeletedAt.IsNotNull()` |
| `"total BETWEEN 10 AND 20"` | `ordersTotal.Between(10.0, 20.0)` |
| `"total NOT BETWEEN ..."` | `ordersTotal.NotBetween(lo, hi)` |
| `"name LIKE 'a%'"` | `usersName.Like("a%")` — `EscapeLike` any user input first |
| `"name ILIKE 'a%'"` | `usersName.ILike("a%")` |
| `"status IN ('a','b')"` | `usersStatus.In("a", "b")` — spread an existing `[]T` as `In(vals...)` |
| `"user_id = users.id"` | `ordersUserID.EqField(usersID)` |
| `"a IS DISTINCT FROM b"` | `a.IsDistinctFrom(b)` |
| `"total > (SELECT ...)"` | `squill.Any(ordersTotal, ">", sub)` |
| `"EXISTS (SELECT ...)"` | `squill.Exists(sub)` |
| `"(a OR b) AND NOT c"` | `squill.And(squill.Or(a, b), squill.Not(c))` |

Dynamic filters accumulate as `[]squill.Expr`, never `[]any`:

```go
conds := []squill.Expr{}
if name != "" {
    conds = append(conds, usersName.Eq(name))
}
if minTotal != 0 {
    conds = append(conds, ordersTotal.Gte(minTotal))
}
q = q.Where(conds...)
```

The same applies inside `squill.And(...)` / `squill.Or(...)` (both `...any`) and
`squill.Not(...)` (a single `any`): a string passed there is raw SQL as well.
Pass the `Expr` values directly and never build one by concatenation.

Nothing in `0.3.10` or `0.4.0` requires this. It is recommended because it is
the only way to make "where did this SQL come from" answerable by reading the
call site, and because tightening these signatures later (a post-`1.0.0`
change, not scheduled) would then be a no-op for your code.

## 3. Porting recipe

1. **One factory per dialect**, created once: `pg.Default`, `oracle.V11`, …
2. **Generate the schema** with `cmd/squill-gen -rows` so table/column
   identifiers are code, not strings (`users`, `UsersID`, `User`).
3. **Rewrite conditions as `Expr`** — `Field.Eq(...)`, `.IsNull()`, `In(...)`,
   and `squill.Raw(...)` only for what has no typed form (§2).
4. **Replace `Build()` with `ToSQL()`** and hand the result to `exec.Exec` /
   `exec.Query` / `exec.WithTx`, or straight to `database/sql`.
5. **Swap scanning** to `exec.StructAll[T]` / `StructScan[T]` against the
   generated row structs. `StructAll` resolves the column mapping once per
   result set and reuses its destinations (`0.3.9`), so the per-row form is now
   the slow one.
6. **Delete `go-sqlbuilder`.** Expected compile failures are the map/struct
   condition types and any `...Flavor` argument — nothing else.

## 4. Interpolation caveat (read before deleting the dependency)

squill does not ship a general string interpolator, but `0.4.4` adds
`stmt.ToRawSQL()` / `squill.ToRawSQL(stmt)` for the literal-SQL path (candidate
implemented on main, security-gated; see
[`handoff-literal-sql.md`](handoff-literal-sql.md)). Prefer it to a local
helper or `go-sqlbuilder`'s interpolator once approved:

```go
sql, err := q.ToRawSQL() // dialect-checked literal SQL, no args
```

It renders bound values through the rendering dialect's literal writer and
**fails closed** by design: NUL rejected everywhere, backslashes rejected on
PostgreSQL (`standard_conforming_strings` is server state), non-ASCII rejected
on MySQL (multibyte client charsets make backslash escaping unsafe), Oracle
booleans rejected, and `time.Time`, slices (other than `[]byte`), structs and
`driver.Valuer`/custom types rejected. Supported kinds are `nil`, bool
(PG/MySQL/SQLite), integers, finite floats, strings and `[]byte` (dialect
hex) — shared binds are inlined at each occurrence; Oracle's 64 KB text cap
applies. For a query carrying an unsupported value kind, keep the bound
`ToSQL()` + params path; a text-only transport that cannot take binds needs a
transport-side codec or one of the workarounds below, not a silent fallback.
Until the `0.4.4` candidate is tagged, a local helper over `ToSQL()` or
`go-sqlbuilder` remains valid for this path.

## 5. Known gaps (by design, not bugs)

- No map/struct → `WHERE`, and no struct → `VALUES`: conditions and insert
  columns are explicit. Codegen supplies identifiers and row structs only.
- No `BuildWithFlavor` equivalent: a statement is bound to its dialect at
  construction.
- `Update.Set(col string, val any)` takes a **string** column and binds `val`;
  pass `squill.Raw("credits + 1")` for expressions. Qualify it
  (`Set("users.name", v)`) in a multi-table `UPDATE ... JOIN`, or MySQL rejects
  the unqualified column as ambiguous.
- `IN` lists and bulk inserts are not split for you before `0.4.0`: a list over
  the server's bind budget (PostgreSQL/MySQL 65,535, SQLite 32,766, Oracle 1,000
  `IN` expressions) builds fine and fails at the server. Pre-split by hand, or
  use `0.4.0`'s `InChunked` / `InsertBuilder.Chunked`. Note `InChunked` splits
  only the **IN-list** cap (Oracle 1,000); PostgreSQL/MySQL/SQLite have none, so
  it renders one list there and the statement-wide bind budget still fails
  closed - batch across statements or bind one array literal for larger sets.
- Render errors surface from `ToSQL()`, not from the builder call. Wrap the call
  site once instead of guessing.
- No `sql.Named`; placeholders are positional and dialect-rewritten for you.

### 5.1 Findings from real ports

Three evaluations against production code (PostgreSQL + Oracle services) reported
these. Two were not squill gaps; one was:

| Reported | Reality |
|---|---|
| "`Where(a, Or(b, c))` renders `a AND b OR c`" | **Was a bug**, fixed: an `Or` group is now parenthesised in every `AND` chain. Regression test: `or_group_test.go`. |
| "`EXTRACT(EPOCH ...)` has no typed form" | It does: `squill.Extract(squill.ExtractEpoch, field)` returns `Value[float64]`. Note the argument order — field token first. |
| "no set-returning function as a `FROM` source" | It works: `squill.As(squill.Func[string]("jsonb_array_elements_text", tags), "tag")` is a valid `From(...)`/`Select(...)` operand. |
| "no array subscripting, `(array_agg(x ORDER BY y))[1]`" | **Was a gap**, added: `squill.Index(expr, 1)`. |

Two behaviours are intentional and need adapting, not fixing:

- **A numbered placeholder cannot be reused.** `Raw("(? = '' OR col = ?)", v, v)`
  renders `($1 = '' OR col = $2)` with the value bound twice. The SQL is
  correct and PostgreSQL accepts the extra parameter, but the arg count grows
  per reuse. If a harness asserts `distinct placeholders == len(args)`, relax it
  to "`?` consumed == `len(args)`".
- **`Limit`/`Offset` are inlined, not bound.** `LIMIT $1` becomes `LIMIT 20`.
  That is deliberate (`uint64` is type-safe and avoids Oracle 12.1 bind quirks),
  but it means a generic "bind everything" audit will flag it.
- **`pg.AnyOf` needs a native array codec.** It binds `[]T` as one parameter;
  pgx encodes it, `lib/pq` needs `pq.Array`, and go-sqlbuilder's `Interpolate`
  text path rejects a non-byte slice with
  `ErrInterpolateUnsupportedArgs: only byte slices are supported`. Use
  `In(...)`/`InChunked(...)` on interpolated transports, or bind a PostgreSQL
  array-literal string (`{"a","b"}`) with `col = ANY($1::text[])` over a params
  transport (verify array handling on that transport first).
- **Chunking scope.** `InChunked` splits only the dialect's IN-list cap (Oracle
  1,000, eight lists max); PostgreSQL/MySQL/SQLite render one list and the
  statement-wide bind budget (65,535 / 32,766) still fails closed after
  rendering. `InsertBuilder.Chunked` returns separate statements - atomic only
  inside a transaction, not across a one-statement-per-call transport.


## 6. Open decisions (none block a port)

These affect `0.4.0`/later and become permanent at `1.0.0`:

- Chunking names: `Field.InChunked(vals, n)` vs `InChunked(n, vals...)`, and
  `InsertBuilder.Chunked(rowsPerChunk)`.
- `Update.Set` shape: keep `string` + `Raw`, or add a `Field`-based variant.
- Retargeting name for `0.5.x` (`ToSQLFor(d)` vs `DB.RenderTo(d, stmt)`).
- `DB.Supports(f Feature) bool` (2 lines; unblocks app-level capability checks).
- Whether the condition methods ever become `...Expr` — not scheduled, and not
  needed for this port.
