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
// unnamed: those simply cannot be referenced by name.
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
