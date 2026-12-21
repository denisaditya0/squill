# Security model

How squill keeps untrusted input out of SQL, where the sharp edges are, and
what to review when changing the builder.

## Trust boundary

| Input kind | Examples | Allowed source | How squill handles it |
|---|---|---|---|
| **Values** | filter values, insert/update payloads, `IN` lists, LIKE patterns | Untrusted user input ✅ | Always bound via `c.bind` (placeholders); delivered as driver args |
| **Identifiers** | table names, column names, aliases, CTE names | Code-defined `Table`/`Field[T]` (generated schema) only | Always quoted through `c.ident` (quote char doubled) |
| **Syntax / structure** | clauses, joins, operators, `ASC`/`DESC`, `LIMIT` values | Builder methods / constants only | Not strings: `Asc`/`Desc` funcs, `uint64` pagination, dedicated nodes |
| **Raw SQL text** | `Raw(sql, args...)`, `RawSQL(sql, args...)` | Code constants only ❌ never user input | `?` placeholders rewritten; **args still bound**; `??` literal `?` |

Rule of thumb: **user input may only ever flow into a value position.** For
anything that must be chosen dynamically from a request (sort column, filter
field, table), map the user's key through a whitelist to a code-level value.

## Why the non-raw path is structural

- Typed predicates bind automatically (`Field[T].Eq(v)` etc.); there is no string
  interpolation to forget.
- `IN (v1, v2, ...)` binds one placeholder per element; empty `In()` renders
  `1 = 0`, empty `NotIn()` renders `1 = 1`.
- `Limit(uint64)` / `Offset(uint64)` accept only unsigned integers; the values
  are emitted as numeric literals and cannot carry SQL. (Oracle 12c `OFFSET`/`FETCH`,
  MySQL/SQLite offset-only tricks, and Oracle 11g `ROWNUM` wrapping all use the
  same safe numeric values.)
- Direction is `Asc`/`Desc`, not a string. Ordering `NULLS` placement is a method.
- Placeholder numbering is centralized in `ctx`, so there is no "forgot an arg"
  class of bug; `Raw` / `RawSQL` also return an error when placeholder count and
  arg count disagree.
- Identifiers are quoted per dialect from `Table`/`Field` objects. Table aliases
  and identifiers with embedded quote characters are escaped by doubling.

### Whitelisting dynamic choices (recommended pattern)

```go
// sort column picked from request -> map key, never concatenated:
sortable := map[string]squill.Expr{
    "name":     usersName,
    "created":  usersCreated,
    "id":       usersID,
}
col, ok := sortable[r.URL.Query().Get("sort")]
if !ok {
    http.Error(w, "bad sort", http.StatusBadRequest)
    return
}
if r.URL.Query().Get("dir") == "desc" {
    q.OrderBy(squill.Desc(col))
} else {
    q.OrderBy(squill.Asc(col))
}
```

Future helpers that fit here: a generic whitelist lookup (map key -> typed
`Expr`), table-enum selection, and `EscapeLike(s)` (see below).

## Sharp edges (what to document and review)

### 1. `Raw` and `RawSQL` SQL text is an escape hatch

- Their **args are bound** and safe; their **SQL string is not escaped or
  parsed** — it is emitted verbatim (apart from `?` -> dialect placeholder).
- Never put user input in the SQL string: not in identifiers, keywords,
  numbers, or `LIKE` patterns. Use values for values.
- `??` renders a literal `?` (needed for operators like PostgreSQL JSONB `?`).
- Placeholder/arg mismatch is an error in both directions (too few args, extra
  args), which prevents silent positional drift.

### 2. LIKE / ILIKE patterns are not parameter-injection, but are wildcard-injectable

`%` and `_` in user input change pattern semantics (`Like("%"+input+"%")`).
Escape `%`, `_`, and the escape character itself, and use an explicit
`ESCAPE` clause. Planned helper: `squill.EscapeLike(s)` -> used as
`usersName.Like("%" + squill.EscapeLike(input) + "%")`. Document the pattern
syntax wherever users pass wildcard input.

### 3. Identifier / type / function names built at runtime

If a name must be dynamic and cannot come from a `Table`/`Field`:

- validate against `^[A-Za-z_][A-Za-z0-9_]*$` (plus optional `schema.` prefix)
  and reject everything else,
- prefer a whitelist over validation,
- never accept dotted multi-token expressions.

Function names, cast type names and raw table strings in `Raw`/strings share
this rule. Savepoint names in `exec.Tx.Savepoint/RollbackTo` are validated with
that identifier pattern (tested with an injection attempt).

### 4. Emulation must not silently diverge

Emulated features are deterministic rewrites and are marked `emulated` in
`featureSupport`:

- `ILIKE` -> `LOWER(a) LIKE LOWER(b)` (locale/ASCII limitations: SQLite
  `LOWER` is ASCII-only; collation differences remain).
- MySQL `NULLS FIRST/LAST` -> leading `IS NULL` / `IS NOT NULL` sort key.
- Oracle omits `AS` for table aliases and the `RECURSIVE` keyword.
- Oracle 11g pagination via nested `ROWNUM`.
- Oracle treats empty string as NULL; beware behavior differences for values.

Unsupported features return `*UnsupportedError` — fail closed. Never add a
silent fallback that changes semantics or needs an extra round-trip without an
explicit design decision.

### 5. Logging, errors and PII

- `ToSQL()` returns `(sql, args)` separately; errors from rendering do not
  include bound args. `Raw` error messages quote the raw SQL fragment so a
  developer can locate it — keep raw SQL free of secrets.
- Do not log `args` by default (passwords, tokens, PII). If debug logging is
  added later, mask values.
- Future codegen (`cmd/squill-gen`) must not print DSNs/passwords; use env vars
  and least-privilege read-only introspection users.

### 6. Exec layer (`squill/exec`)

- `WithTx` / `WithTxOptions` roll back on returned errors and panics (panic is
  re-raised after rollback). Commit is explicit.
- Use context timeouts and least-privilege database roles at call sites.
- Driver-level `Tx.ExecContext` etc. are exposed for raw commands: same
  constants-only rule applies to their query strings.

### 7. Codegen / DDL (future)

- Introspection queries must be read-only and limit output to the target schema.
- Generated schema files are the trust boundary for identifiers; review their
  diffs like code.
- Generated DDL builders must validate dynamic type/name inputs as above.

## Test expectations for security-relevant changes

- Quoting/escaping tests for identifiers containing quote characters and dots.
- Placeholder/arg mismatch errors for `Raw` and `RawSQL`.
- Savepoint name rejection tests.
- Unknown dialect features return `*UnsupportedError`.
- When adding `EscapeLike`, test `%`, `_`, escape char, and combinations.

## Review checklist

- [ ] No user input reaches identifier/type/function/raw SQL positions.
- [ ] Values use `bindVal` / `c.bind` (never `fmt.Sprintf` into SQL).
- [ ] Dynamic choices are whitelisted to typed code values.
- [ ] New dialect behavior is `native` / `emulated` / `unsupported` in
      `features.go`, with behavior test + README regen.
- [ ] Errors do not leak secrets or bound args.
- [ ] Any new `Raw`-like API documents the constant-only rule.
