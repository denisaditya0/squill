package squill

// optionalEqExpr renders the "empty filter value means all rows" predicate:
//
//	($n = '' OR "col" = $n)
//
// An empty filter value short-circuits in OptionalEq to the constant predicate
// `1 = 1`, so it cannot depend on a dialect's empty-string rules (Oracle treats
// the empty string as NULL, where both branches would be UNKNOWN and match
// zero rows).
//
// Numbered-placeholder dialects bind a non-empty value once and reuse the
// marker; positional (?) dialects bind it twice so the SQL stays correct. NULL
// columns keep normal comparison semantics: they are excluded by `col = $n`.
type optionalEqExpr struct {
	lhs Value[string]
	v   string
}

func (e optionalEqExpr) writeSQL(c *ctx) {
	if e.v == "" {
		c.write("1 = 1")
		return
	}
	c.writeByte('(')
	if !c.literal && c.canReusePlaceholders() {
		n := c.bindIndex(e.v)
		c.writePlaceholder(n)
		c.write(" = '' OR ")
		e.lhs.writeSQL(c)
		c.write(" = ")
		c.writePlaceholder(n)
	} else {
		c.bind(e.v)
		c.write(" = '' OR ")
		e.lhs.writeSQL(c)
		c.write(" = ")
		c.bind(e.v)
	}
	c.writeByte(')')
}

// OptionalEq renders the optional-filter idiom: when v is empty the predicate
// is true for every row, otherwise it compares col = v. The non-empty value
// stays bound in both branches; an empty value renders `1 = 1` with no bind.
//
//	// ?env=  -> all rows; ?env=prod -> only prod
//	q.Where(squill.OptionalEq(envCol, env))
//
// PostgreSQL/Oracle bind a non-empty value once ($n appears twice);
// MySQL/SQLite bind it twice.
func OptionalEq(col Value[string], v string) Expr {
	if v == "" {
		return rawExpr{s: "1 = 1"}
	}
	return optionalEqExpr{lhs: col, v: v}
}

// optionalILikePrefixExpr renders the optional case-insensitive prefix filter:
//
//	($n = '' OR "col" ILIKE $n || '%')  -> ours: ($n = '' OR col ILIKE $m)
//
// The prefix is escaped with EscapeLike and the pattern is computed once in
// the constructor (EscapeLike(v)+"%"), so no dialect-specific concatenation is
// needed and `%`/`_` in the prefix are literal. An empty prefix short-
// circuits to `1 = 1` (including NULL rows on every dialect, not subject to
// Oracle's empty-string-is-NULL rule). The pattern branch follows the ILIKE capability
// (native, or the deterministic LOWER() ... LIKE LOWER() emulation) with an
// explicit ESCAPE clause.
type optionalILikePrefixExpr struct {
	lhs     Value[string]
	prefix  string
	pattern string
}

func (e optionalILikePrefixExpr) writeSQL(c *ctx) {
	if e.prefix == "" {
		c.write("1 = 1")
		return
	}
	c.writeByte('(')
	c.bind(e.prefix)
	c.write(" = '' OR ")
	ilikeExpr{
		lhs:    e.lhs,
		rhs:    bindVal{v: e.pattern},
		escape: true,
	}.writeSQL(c)
	c.writeByte(')')
}

// OptionalILikePrefix renders the optional case-insensitive "starts with"
// filter: an empty prefix means every row (`1 = 1`, no binds), otherwise
// col ILIKE '<prefix>%'. The prefix is treated literally (EscapeLike), so
// caller wildcards do not leak into the pattern, and it is always bound - two
// binds, the sentinel and the pattern. ILIKE is native on PostgreSQL and
// emulated with LOWER() ... LIKE LOWER() elsewhere, exactly like Field.ILike.
func OptionalILikePrefix(col Value[string], prefix string) Expr {
	if prefix == "" {
		return rawExpr{s: "1 = 1"}
	}
	return optionalILikePrefixExpr{lhs: col, prefix: prefix, pattern: EscapeLike(prefix) + "%"}
}
