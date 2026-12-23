package squill

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// DerivedTable is an alias-qualified subquery source. It renders like Subquery
// in FROM / JOIN and also hands out typed field handles qualified by the alias,
// so a derived-table reference cannot become ambiguous when another relation is
// joined or nested.
type DerivedTable struct {
	src   subqueryExpr
	alias string
	known bool
	names map[string]struct{}
}

// SubqueryAs wraps a subquery for FROM / JOIN and returns an alias handle:
//
//	d := squill.SubqueryAs(db.Select(eventsID, eventsService).From(events), "d")
//	db.Select(d.Field[string]("service"), squill.CountStar()).From(d)
//	// SELECT "d"."service", COUNT(*) FROM (SELECT ...) AS "d"
//
// It is the scoped counterpart of Subquery, which keeps returning an Expr. The
// qualifier is rendered by every dialect's identifier rules; an empty alias
// fails at ToSQL. When q is a Select/Union builder the handle validates the
// output name against its projection (As aliases, bare fields and aliased
// subqueries), failing closed with the available names; for an opaque query
// (Raw or an arbitrary Expr) the name is unchecked. T is the caller's
// declaration and is not cross-checked: the builder has no expression type
// inference.
func SubqueryAs(q any, alias string) *DerivedTable {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	names, known := projectionNames(e)
	return &DerivedTable{
		src:   subqueryExpr{q: e, alias: alias},
		alias: alias,
		known: known,
		names: names,
	}
}

func (d *DerivedTable) writeSQL(c *ctx) {
	if d == nil {
		c.fail(errors.New("squill: nil derived table"))
		return
	}
	if d.alias == "" {
		c.fail(errors.New("squill: SubqueryAs requires a non-empty alias"))
		return
	}
	d.src.writeSQL(c)
}

// Alias returns the derived table's alias ("" for a nil handle).
func (d *DerivedTable) Alias() string {
	if d == nil {
		return ""
	}
	return d.alias
}

// Field returns a typed column handle qualified by the alias: "alias"."name".
// An unknown output name (when the projection is known) fails at ToSQL with the
// available names; see SubqueryAs for the typing caveat.
func (d *DerivedTable) Field[T any](name string) Value[T] {
	if d == nil {
		return NewValue[T](Err(errors.New("squill: nil derived table")))
	}
	return scopedField[T](d.alias, name, d.known, d.names, "derived table")
}

// Field returns a typed column handle qualified by the CTE name. When the CTE
// declares Columns(...) - or its query is a Select/Union builder whose
// projection is known - an unknown output name fails at ToSQL; otherwise the
// handle is unchecked. Ref() keeps returning the plain *Table.
func (cte *CTE) Field[T any](name string) Value[T] {
	if cte == nil {
		return NewValue[T](Err(errors.New("squill: nil CTE")))
	}
	if len(cte.cols) > 0 {
		names := make(map[string]struct{}, len(cte.cols))
		for _, col := range cte.cols {
			names[col] = struct{}{}
		}
		return scopedField[T](cte.name, name, true, names, "CTE")
	}
	names, known := projectionNames(cte.query)
	return scopedField[T](cte.name, name, known, names, "CTE")
}

// scopedField builds the alias-qualified field, failing closed through an Err
// node when the name is provably unknown.
func scopedField[T any](qualifier, name string, known bool, names map[string]struct{}, what string) Value[T] {
	if qualifier == "" {
		return NewValue[T](Err(fmt.Errorf("squill: %s requires a non-empty alias", what)))
	}
	if name == "" {
		return NewValue[T](Err(fmt.Errorf("squill: %s %q requires a non-empty column name", what, qualifier)))
	}
	if known {
		if _, ok := names[name]; !ok {
			return NewValue[T](Err(fmt.Errorf("squill: %s %q has no output column %q (available: %s)",
				what, qualifier, name, sortedNames(names))))
		}
	}
	return NewField[T](NewTable(qualifier), name)
}

// projectionNames extracts the output names a subquery exposes, and whether
// they are known. A builder's projection is known even when some items are
// unnamed (those cannot be referenced by name), except when not a single item
// has a determinable name: that is an unknown set, not an empty one, so a
// scoped Field stays unchecked instead of failing with "available: none".
func projectionNames(e Expr) (map[string]struct{}, bool) {
	switch x := e.(type) {
	case *SelectBuilder:
		if x == nil || len(x.cols) == 0 {
			return nil, false // SELECT * exposes an unknown set
		}
		names := make(map[string]struct{}, len(x.cols))
		for _, col := range x.cols {
			if n := outputName(col); n != "" {
				names[n] = struct{}{}
			}
		}
		if len(names) == 0 {
			return nil, false
		}
		return names, true
	case *UnionBuilder:
		if x == nil || len(x.parts) == 0 {
			return nil, false
		}
		return projectionNames(x.parts[0].q)
	case *DerivedTable:
		if x == nil || !x.known {
			return nil, false
		}
		return x.names, true
	default:
		return nil, false
	}
}

// concreteName returns the output name of a leaf node, without unwrapping a
// typed Value. Kept separate so outputName unwraps at most one provider: an
// aggregate's embedded Value points back at the aggregate itself.
func concreteName(e Expr) (string, bool) {
	switch x := e.(type) {
	case aliasExpr:
		return x.alias, true
	case columnNode:
		return x.name, true
	case Col:
		return x.name, true
	case subqueryExpr:
		return x.alias, true
	case outputRefExpr:
		return x.alias, true
	case rawExpr:
		if n := rawProjectionName(x.s); n != "" {
			return n, true
		}
		return "", false
	default:
		return "", false
	}
}

func outputName(e Expr) string {
	if n, ok := concreteName(e); ok {
		return n
	}
	if v, ok := e.(exprNodeProvider); ok {
		if n, ok := concreteName(v.exprNode()); ok {
			return n
		}
	}
	return ""
}

func sortedNames(names map[string]struct{}) string {
	if len(names) == 0 {
		return "none"
	}
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	sort.Strings(out)
	return strings.Join(out, ", ")
}

type rawTok struct {
	raw   string
	text  string // unquoted identifier for quote '"', raw word otherwise
	quote byte   // 0 plain word, '"' double-quoted identifier, '\'' string literal
}

// rawProjectionName derives an output column name from a raw SQL projection: a
// simple (optionally table-qualified and/or double-quoted) identifier, or an
// expression with a trailing top-level `AS alias`. Anything else (for example
// an unaliased count(*)) has no deterministic name and returns "".
func rawProjectionName(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	if name := rawAsAlias(s); name != "" {
		return name
	}
	if name, ok := identTail(s); ok {
		return name
	}
	return ""
}

// rawAsAlias returns the identifier after a trailing top-level AS keyword.
func rawAsAlias(s string) string {
	toks := rawTopTokens(s)
	n := len(toks)
	if n < 2 {
		return ""
	}
	asTok := toks[n-2]
	if asTok.quote != 0 || !strings.EqualFold(asTok.raw, "AS") {
		return ""
	}
	last := toks[n-1]
	if last.quote == 0 || last.quote == '"' {
		if last.text != "" {
			return last.text
		}
	}
	return ""
}

// rawTopTokens tokenizes the top-level words and quoted tokens of a raw
// expression, skipping anything inside parentheses (so the AS inside
// CAST(x AS int) is not mistaken for an alias).
func rawTopTokens(s string) []rawTok {
	var toks []rawTok
	depth := 0
	for i := 0; i < len(s); {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '"' || c == '\'':
			q := c
			start := i
			i++
			var b strings.Builder
			closed := false
			for i < len(s) {
				if s[i] == q {
					if i+1 < len(s) && s[i+1] == q {
						b.WriteByte(q)
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(s[i])
				i++
			}
			if depth == 0 && closed {
				toks = append(toks, rawTok{raw: s[start:i], text: b.String(), quote: q})
			}
		case c == '(':
			depth++
			i++
		case c == ')':
			if depth > 0 {
				depth--
			}
			i++
		case isIdentStart(c):
			start := i
			i++
			for i < len(s) && isIdentPart(s[i]) {
				i++
			}
			if depth == 0 {
				toks = append(toks, rawTok{raw: s[start:i], text: s[start:i]})
			}
		default:
			i++
		}
	}
	return toks
}

// identTail parses an optionally qualified identifier (a, t.a, "t"."a b") and
// returns its final segment.
func identTail(s string) (string, bool) {
	i := 0
	last := ""
	saw := false
	for {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		var part string
		if s[i] == '"' {
			var b strings.Builder
			i++
			closed := false
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				b.WriteByte(s[i])
				i++
			}
			if !closed || b.Len() == 0 {
				return "", false
			}
			part = b.String()
		} else if isIdentStart(s[i]) {
			start := i
			i++
			for i < len(s) && isIdentPart(s[i]) {
				i++
			}
			part = s[start:i]
		} else {
			return "", false
		}
		last = part
		saw = true
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			return last, true
		}
		if s[i] != '.' {
			return "", false
		}
		i++
	}
	if !saw {
		return "", false
	}
	return last, true
}

func isIdentStart(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c >= 0x80
}

func isIdentPart(c byte) bool {
	return isIdentStart(c) || (c >= '0' && c <= '9')
}
