package squill

import (
	"errors"
	"fmt"
)

// DialectMismatchError is returned at render time when a dialect-only helper
// expression is used with a factory for another dialect. It is a caller bug
// (the wrong package's helper), not a target capability limit: see
// UnsupportedError for the latter.
type DialectMismatchError struct {
	Helper  string // "pg.JSONPathExists" - the exported helper name
	Owner   string // the dialect that owns the syntax, e.g. "postgresql"
	Dialect string // the dialect the statement was rendered for
}

func (e *DialectMismatchError) Error() string {
	return fmt.Sprintf("squill: %s belongs to dialect %s and cannot render for %s", e.Helper, e.Owner, e.Dialect)
}

// Owned marks e as dialect-only syntax that belongs to owner:
//
//	pg.JSONPathExists(doc, "k") == NewValue[bool](Owned(pg.Default.Dialect(),
//	    "pg.JSONPathExists", Op(doc, "?", RawValue[any]("?::text", k))))
//
// Rendering it for the owning dialect family (PostgreSQL, MySQL, SQLite, or
// Oracle 12c/11g together) delegates unchanged, so SQL and args are
// byte-identical. Any other factory, including a custom dialect built with
// NewDialect, fails closed with *DialectMismatchError before any SQL is
// returned. Dialect packages wrap their exported expressions with it; see
// docs/dialect-ownership.md.
func Owned(owner Dialect, helper string, e Expr) Expr {
	switch {
	case owner == nil:
		return errExpr{err: errors.New("squill: Owned requires an owner dialect")}
	case helper == "":
		return errExpr{err: errors.New("squill: Owned requires a helper name")}
	case e == nil:
		return errExpr{err: errors.New("squill: Owned requires an expression")}
	}
	return ownedExpr{owner: owner, helper: helper, e: e}
}

type ownedExpr struct {
	owner  Dialect
	helper string
	e      Expr
}

func (o ownedExpr) writeSQL(c *ctx) {
	if !sameDialectFamily(o.owner, c.d) {
		c.fail(&DialectMismatchError{Helper: o.helper, Owner: o.owner.Name(), Dialect: c.d.Name()})
		return
	}
	o.e.writeSQL(c)
}

// sameDialectFamily reports whether owner and render are the same dialect or
// belong to the same built-in family: the oracle package serves both Oracle
// 12c and 11g, so its helpers must work through either factory. A dialect
// instance built with NewDialect matches only itself, never a built-in.
func sameDialectFamily(owner, render Dialect) bool {
	if owner == nil || render == nil {
		return false
	}
	if fo, ok := builtinFamily(owner); ok {
		fr, ok := builtinFamily(render)
		return ok && fo == fr
	}
	if o, ok := owner.(interface{ sameDialectInstance(Dialect) bool }); ok {
		return o.sameDialectInstance(render)
	}
	return false
}

// builtinFamily maps a built-in dialect to its owning package family. Custom
// NewDialect instances (id "") and external Dialect implementations are not
// built-ins.
func builtinFamily(d Dialect) (string, bool) {
	x, ok := d.(*dialect)
	if !ok {
		return "", false
	}
	switch x.id {
	case idPostgres:
		return "postgresql", true
	case idMySQL:
		return "mysql", true
	case idSQLite:
		return "sqlite", true
	case idOracle12, idOracle11:
		return "oracle", true
	default:
		return "", false
	}
}

func (d *dialect) sameDialectInstance(other Dialect) bool {
	o, ok := other.(*dialect)
	return ok && o == d
}
