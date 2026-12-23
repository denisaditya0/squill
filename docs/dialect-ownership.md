# Dialect-specific helper ownership

How squill keeps dialect-only SQL (`pg.JSONGet`, `oracle.ToDate`, `mysql.Ago`,
...) from being rendered by a different factory. It complements
[`reference.md`](reference.md) §4/§6 (portable expressions and the capability
matrix) and is policy for any dialect package added in `0.7.0`+.

Status: **shipped in `v0.4.3`** - `Owned`/`DialectMismatchError` in
`owned.go`, a per-package `owned.go` wrapper, and all 47 helpers wrapped with
`ownership_test.go` tables per package. §1 describes the problem as it was
before the retrofit. `0.4.5` adds derived dialects (`DeriveDialect`): they keep
the base built-in family for these helpers but get their own instance identity
for user-owned helpers; nested statements from another dialect identity fail
closed with the same error shape (`Helper: "nested statement"`).

## 1. Why: helpers had no dialect identity

A dialect helper is an ordinary core node built from `Op`/`Func`/`Keyword`/
`Raw`/`Value`. Nothing records which dialect's syntax it emits, so a statement
built with `pg.Default` and a helper rendered through `mysql.Default.Select(...)`
still renders - the builder does not notice.

The failure is deferred to the server, and it is not always an error:

| Helper | Rendered SQL | Through another factory today |
|---|---|---|
| `pg.Now` | `now()` | valid in MySQL too, but MySQL `NOW()` is the **statement** start while PostgreSQL `now()` is the **transaction** start - silently different clock |
| `sqlite.Now` | `CURRENT_TIMESTAMP` | valid in PostgreSQL, where it is transaction-start and time-zone aware; SQLite's is UTC - silently different |
| `mysql.Now` | `NOW()` | valid in PostgreSQL, statement-vs-transaction difference again |
| `oracle.ToDate` | `TO_DATE(:1, 'YYYY-MM-DD')` | PostgreSQL has a same-named `to_date(text,text)` with a different format model and return type - it resolves or fails differently, never the intended conversion |
| `mysql.JSONExtract` / `sqlite.JSONExtract` | `JSON_EXTRACT(doc, '$...')` | the other engine may resolve a same-named function with different return typing/path rules - potentially **silently different** |
| `pg.JSONPathExists` (`?`) | `doc ? $1::text` | `?` is MySQL/SQLite's placeholder and an invalid operator - **placeholder corruption**, not a clean error |
| `pg.JSONGet` (`->`, `::text`) | `doc -> $1::text` | `::` cast is PostgreSQL-only: syntax error before the arrow's MySQL meaning can apply |
| `pg.RegexMatch` (`~`) | `v ~ $1::text` | `~` is unary bitwise NOT in MySQL, absent in SQLite - error or nonsense |
| `pg.ArrayContains` (`@>`) | `a @> b` | no such operator outside PostgreSQL - runtime error |
| `pg.WasInserted` | `(xmax = 0)` | unknown column - runtime error |
| `sqlite.Ago` | `datetime('now', '-35 minutes')` | no `datetime()` in PG/MySQL/Oracle - runtime error |
| `mysql.Ago` | `(now() - INTERVAL 35 MINUTE)` | interval spelling is MySQL-only - runtime error |
| `pg.Ago` | `(now() - INTERVAL '35' MINUTE)` | MySQL accepts the syntax, but the anchor is MySQL's statement clock - silently different |
| `pg.AnyOf` | `"col" = ANY($1)` | MySQL/Oracle `ANY` requires a subquery - error |

Three classes matter: clean runtime errors (annoying), **silent semantic
differences** (the clock helpers, `oracle.ToDate` on PostgreSQL, same-named JSON
functions) and **placeholder corruption** (`?` operator). Silently different
output is the reason detection has to happen at render time, in the builder.

## 2. What exists (inventory as of `0.4.3`)

All dialect-only expressions live in the dialect packages; the per-dialect
`Select`/`InsertInto`/... wrappers are already bound to that package's `Default`
and need nothing. 47 helpers:

| Package | Helpers |
|---|---|
| `pg` (26) | `AnyOf`; `JSONGet`, `JSONGetText`, `JSONGetIdx`, `JSONPathGet`, `JSONPathGetText`, `JSONContains`, `JSONPathExists`; `RegexMatch`, `RegexIMatch`, `RegexNotMatch`, `RegexNotIMatch`; `TextSearchMatch`; `ArrayContains`, `ArrayContainedBy`, `ArrayOverlaps`; `Now`, `ClockTimestamp`, `StatementTimestamp`, `LocalTimestamp`, `Ago`, `WasInserted`; `ToChar`, `JSONBArrayElementsText`, `Concat`, `GenRandomUUID` |
| `mysql` (8) | `JSONExtract`, `JSONUnquote`, `JSONContains`, `JSONOverlaps`, `JSONSet`, `RegexpMatch`, `Now`, `Ago` |
| `sqlite` (6) | `JSONExtract`, `JSONSet`, `JSONType`, `JSONValid`, `Now`, `Ago` |
| `oracle` (7) | `ToDate`, `ToChar`, `RegexpLike`, `JSONValue`, `JSONQuery`, `Now`, `Ago` |

The dialect-only helpers also appear as owner-only rows in the function matrix
(`to_char`, `jsonb_array_elements_text`, `concat`, `gen_random_uuid`), with gap
entries for the dialects that lack them; there is no core callable helper.

`oracle.ValidDateFormat` is a predicate, not an expression: no ownership needed.
Portable constructs (`SubInterval`, `IntervalValue`, `Func`, `Op`, ...) stay in
core and are governed by `features.go` cells, not by this document.

## 3. Mechanism: an owned-expression node in the root package

Wrapper packages cannot implement `Expr` (`writeSQL` is unexported), so the tag
has to be a root node that a wrapper composes:

```go
// root, package squill
func Owned(owner Dialect, helper string, e Expr) Expr

type ownedExpr struct {
    owner  Dialect // the package's Default dialect value
    helper string  // "pg.JSONPathExists", for the error
    e      Expr
}
```

`ownedExpr.writeSQL` matches the render dialect to the owner by **built-in
family** (PostgreSQL, MySQL, SQLite, and Oracle 12c/11g as one `oracle` family,
because the `oracle` package serves both factories) and by **instance identity**
for a dialect built with `NewDialect`; anything else fails closed:

```go
type DialectMismatchError struct {
    Helper  string // "oracle.ToDate"
    Owner   string // "oracle (12c+)"
    Dialect string // "mysql"
}
// squill: oracle.ToDate belongs to dialect oracle (12c+) and cannot render for mysql
```

- Not a `features.go` cell: this is identity, not a support level. A feature
  cell would let one dialect claim another's syntax, which is exactly the bug.
- Not an `UnsupportedError`: there is no `Feature` to point at, and callers
  should be able to `errors.As` the ownership failure specifically.
- A rebuilt-but-equivalent custom dialect (a `NewDialect("postgresql")`
  instance) does not match a built-in owner and fails closed; a `NewDialect`
  owner matches only its own instance. Use the built-in value, as every
  example does.
- A derived dialect (`DeriveDialect(squill.Postgres)`, ...) still matches the
  base built-in family for existing package helpers (`pg.*`, `mysql.*`,
  `sqlite.*`, `oracle.*`), so they render unchanged through the derived
  factory. Its own instance identity is distinct: `Owned(ext, ...)` matches
  only that derived instance, never the base or another derived instance. A
  `NewDialect` base is matched by its own derived copy only; base and derived
  are separate instances.
- Nested statements (builders, CTE/UNION/derived queries) must have the exact
  same dialect identity as the outer render dialect. Mixing `pg.Default` with
  a derived PostgreSQL instance, or two derived instances, fails at
  `ToSQL()`/`ToRawSQL()` with `*DialectMismatchError{Helper: "nested statement",
  Owner: origin, Dialect: render}` and no SQL. This is identity, not family:
  `Owned` keeps family compatibility as above, while statement composition
  requires the same dialect value.
- `oracle` helpers work through both `oracle.Default`/`V12` and `oracle.V11`;
  the error still reports the owner as the package `Default` (`oracle (12c+)`).
- Owner rendering stays byte-identical: the node delegates after the check, so
  SQL/args are unchanged for correct use.

Each wrapper gets a one-line helper and every exported expression goes through
it:

```go
func own(name string, e squill.Expr) squill.Expr { return squill.Owned(Default.Dialect(), name, e) }

func JSONPathExists(doc any, key string) squill.Value[bool] {
    return squill.NewValue[bool](own("pg.JSONPathExists", squill.Op(doc, "?", squill.RawValue[any]("?::text", key))))
}
```

Cost: one interface boxing per helper expression at build time; measure with
`bench_test.go` before landing if the count matters (no change to the render hot
path beyond a type assertion and a pointer compare per owned node).

## 4. Policy for new dialect DSL

1. If the construct is portable, it belongs in core with `features.go` cells
   (native / deterministic emulation / `SupportNone`). Never "own" a portable
   construct.
2. If it exists only for one dialect, it lives in that dialect package, is built
   only from core nodes, and **every** exported expression wraps `Owned(owner,
   helper, ...)`. The helper name is the exported Go path.
3. Never translate a dialect-only function into a similarly named one in another
   dialect (`LEAST`/`min`, `to_char`/`DATE_FORMAT`, `TO_DATE`/`to_date`). If the
   semantics can be pinned, add an explicit core helper with cells; otherwise
   keep the helper dialect-only and record the gap/alternate (see
   [`handoff-port-feedback.md`](handoff-port-feedback.md) §2.7).
4. Custom dialects built with `NewDialect` cannot claim a built-in helper (the
   owner identity never matches); they compose core nodes or `Func`. This is by
   design and needs no public cell hook.
5. The escape hatch `Func[T](name, args...)` stays caller-owned: ownership cannot
   validate a function name, and a port report marks `Func` as unknown
   portability.

## 5. Tests and retrofit

- Retrofit status: **shipped in `v0.4.3`** - `owned.go`
  (`Owned`, `DialectMismatchError`), per-package `owned.go` (`own`), every
  helper wrapped, and a `ownership_test.go` table per package covering all
  helpers × the five built-in dialects, plus `owned_test.go` for the family,
  custom-dialect and invalid-argument cases.
- Per package, a table of every helper × all five factories: the owner renders
  today's SQL byte-for-byte, every other factory returns
  `*DialectMismatchError` naming helper, owner and render dialect; one
  `errors.As` case per class.
- Retrofit is mechanical (wrap each return) and is a **behaviour change only for
  wrong-factory use**: silent bad SQL becomes a build-time error. Note it in the
  release notes and in `security.md` if a new sink appears.
- New dialect package (`0.7.0`+): add its helpers to the same table and to the
  inventory above; the ownership rule is part of
  [`adding-a-dialect.md`](adding-a-dialect.md).
- Tooling: the `0.5.x` portability report can flag owned nodes whose owner is not
  the target dialect without rendering; the `0.8.x` analyzer rule is "owned
  expression used with another factory".

## 6. Non-goals

- Deciding whether a dialect *has* the function (that is the server's job; a
  correct-dialect helper that names a missing function fails at execution as
  today).
- Automatic translation between dialects, SQL parsing, or runtime schema checks.
- Changing `Dialect`, `Expr` or `Statement` signatures; `Owned` is additive.
- Ownership for portable core helpers (`Coalesce`, `Least`, ...) - they use
  capability cells.
