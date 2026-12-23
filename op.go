package squill

import (
	"errors"
	"fmt"
	"strings"
)

// validOpToken reports whether op is a single SQL operator token composed of
// safe operator characters. It rejects whitespace, quotes, semicolons, comment
// openers and anything else that could escape an operator position.
func validOpToken(op string) bool {
	if op == "" {
		return false
	}
	for i := 0; i < len(op); i++ {
		c := op[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9':
		case strings.ContainsRune("_<>!=~@?#&|+*/%^-", rune(c)):
		default:
			return false
		}
	}
	return !strings.Contains(op, "--") && !strings.Contains(op, "/*") && !strings.Contains(op, "*/")
}

// opExpr renders (lhs <op> rhs) with a fixed operator token.
type opExpr struct {
	lhs Expr
	op  string
	rhs Expr
	ok  bool
}

func (e opExpr) writeSQL(c *ctx) {
	if !e.ok {
		c.fail(fmt.Errorf("squill: Op: invalid operator token %q", e.op))
		return
	}
	c.writeByte('(')
	writeOpOperand(c, e.lhs)
	c.writeByte(' ')
	c.write(e.op)
	c.writeByte(' ')
	writeOpOperand(c, e.rhs)
	c.writeByte(')')
}

// writeOpOperand renders one side of Op, wrapping a compound expression that
// does not parenthesise itself (a comparison, IN, LIKE, AND/OR, NOT, a postfix
// test). Without this, Op(iteration.Eq(1), "=", flag) rendered
// ("iteration" = $1 = $2), a chained comparison whose meaning is not the tree
// the caller built.
func writeOpOperand(c *ctx, e Expr) {
	if operandNeedsParens(e) {
		c.writeByte('(')
		e.writeSQL(c)
		c.writeByte(')')
		return
	}
	e.writeSQL(c)
}

// operandNeedsParens reports whether e is a precedence-sensitive expression
// that renders without its own outer parentheses. It unwraps one typed Value
// layer (Value[T] is the usual operand shape); a node that writes its own
// parentheses (opExpr, arithExpr, collate, subquery, CASE, function calls,
// literals, columns, Raw) is left as written.
func operandNeedsParens(e Expr) bool {
	if isUnparenthesisedCompound(e) {
		return true
	}
	if v, ok := e.(exprNodeProvider); ok {
		if n := v.exprNode(); n != nil {
			return isUnparenthesisedCompound(n)
		}
	}
	return false
}

func isUnparenthesisedCompound(e Expr) bool {
	switch e.(type) {
	case binaryExpr, condList, inExpr, inChunkedExpr, inQueryExpr,
		likeExpr, ilikeExpr, distinctExpr, boolTestExpr, postfixExpr,
		existsExpr, quantifiedExpr, rowInExpr, notExpr:
		return true
	default:
		return false
	}
}

// Op combines two operands with a fixed SQL operator token: (lhs op rhs).
// lhs follows the usual expression rules (Expr, or raw SQL string); a non-Expr
// rhs is bound as a parameter. op must be a code-level constant token such as
// "->>", "@>", "~" or "&&" - never user input (the token is validated and
// rejected if it contains whitespace, quotes, semicolons or comment markers).
//
// Prefer the dialect helper packages (pg, mysql, sqlite, oracle) and the
// portable RegexMatch/RegexNotMatch helpers, which wrap Op with typed
// functions and correct casts.
func Op(lhs any, op string, rhs any) Expr {
	le := toExpr(lhs)
	if le == nil {
		le = invalidExpr{lhs}
	}
	var re Expr
	if e, ok := rhs.(Expr); ok {
		re = e
	} else {
		re = bindVal{v: rhs}
	}
	return opExpr{lhs: le, op: op, rhs: re, ok: validOpToken(op)}
}

type regexExpr struct {
	lhs     Expr
	pattern string
	not     bool
}

func (e regexExpr) writeSQL(c *ctx) {
	if !c.d.Supports(FeatureRegexMatch) {
		c.unsupported(FeatureRegexMatch)
		return
	}
	style := regexNone
	if r, ok := c.d.(regexImplementer); ok {
		style = r.regexImplementation()
	}
	if e.lhs == nil {
		c.fail(errors.New("squill: RegexMatch requires a value expression"))
		return
	}
	switch style {
	case regexTilde:
		// PostgreSQL operator form: (lhs ~ pattern) / (lhs !~ pattern).
		c.writeByte('(')
		e.lhs.writeSQL(c)
		if e.not {
			c.write(" !~ ")
		} else {
			c.write(" ~ ")
		}
		c.bind(e.pattern)
		c.writeByte(')')
	case regexFunc:
		// MySQL and Oracle condition form: REGEXP_LIKE(lhs, pattern).
		if e.not {
			c.write("NOT ")
		}
		c.write("REGEXP_LIKE(")
		e.lhs.writeSQL(c)
		c.write(", ")
		c.bind(e.pattern)
		c.writeByte(')')
	default:
		c.unsupported(FeatureRegexMatch)
	}
}

// RegexMatch renders a regular-expression match condition (for use in WHERE /
// HAVING): PostgreSQL `(lhs ~ pattern)`, MySQL and Oracle
// `REGEXP_LIKE(lhs, pattern)` with the pattern bound as a parameter. SQLite
// returns *UnsupportedError (FeatureRegexMatch). v follows normal expression
// rules; pattern must be escaped/anchored by the caller (it is a bound value,
// not interpolated).
func RegexMatch(v any, pattern string) Expr {
	return regexExpr{lhs: exprOrInvalid(v), pattern: pattern}
}

// RegexNotMatch is the negation of RegexMatch.
func RegexNotMatch(v any, pattern string) Expr {
	return regexExpr{lhs: exprOrInvalid(v), pattern: pattern, not: true}
}
