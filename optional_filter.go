package squill

// optionalEqExpr renders the "empty filter value means all rows" predicate:
//
//	($n = '' OR "col" = $n)
//
// Numbered-placeholder dialects bind the value once and reuse the marker;
// positional (?) dialects bind it twice so the SQL stays correct. NULL columns
// keep normal comparison semantics: they are excluded by `col = $n` and are
// still included when the sentinel is empty (the first branch is true).
type optionalEqExpr struct {
	lhs Value[string]
	v   string
}

func (e optionalEqExpr) writeSQL(c *ctx) {
	c.writeByte('(')
	if c.canReusePlaceholders() {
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
// is true for every row, otherwise it compares col = v. The value stays bound
// in both branches, and the empty sentinel is bound too - it is never inlined.
//
//	// ?env=  -> all rows; ?env=prod -> only prod
//	q.Where(squill.OptionalEq(envCol, env))
//
// PostgreSQL/Oracle bind v once ($n appears twice); MySQL/SQLite bind it twice.
func OptionalEq(col Value[string], v string) Expr {
	return optionalEqExpr{lhs: col, v: v}
}

// optionalILikePrefixExpr renders the optional case-insensitive prefix filter:
//
//	($n = '' OR "col" ILIKE $n || '%')  -> ours: ($n = '' OR col ILIKE $m)
//
// The prefix is escaped with EscapeLike and the pattern is the separate bind
// EscapeLike(v)+"%", so no dialect-specific concatenation is needed and `%`/`_`
// in the prefix are literal. The pattern branch follows the ILIKE capability
// (native, or the deterministic LOWER() ... LIKE LOWER() emulation) with an
// explicit ESCAPE clause.
type optionalILikePrefixExpr struct {
	lhs    Value[string]
	prefix string
}

func (e optionalILikePrefixExpr) writeSQL(c *ctx) {
	c.writeByte('(')
	c.bind(e.prefix)
	c.write(" = '' OR ")
	ilikeExpr{
		lhs:    e.lhs,
		rhs:    bindVal{v: EscapeLike(e.prefix) + "%"},
		escape: true,
	}.writeSQL(c)
	c.writeByte(')')
}

// OptionalILikePrefix renders the optional case-insensitive "starts with"
// filter: an empty prefix means every row, otherwise col ILIKE '<prefix>%'.
// The prefix is treated literally (EscapeLike), so caller wildcards do not
// leak into the pattern, and it is always bound - two binds, the sentinel and
// the pattern. ILIKE is native on PostgreSQL and emulated with
// LOWER() ... LIKE LOWER() elsewhere, exactly like Field.ILike.
func OptionalILikePrefix(col Value[string], prefix string) Expr {
	return optionalILikePrefixExpr{lhs: col, prefix: prefix}
}
