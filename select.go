package squill

import (
	"errors"
	"fmt"
	"strconv"
)

// DB is a dialect-bound query factory (think jOOQ's DSLContext without the
// executor). Create it once with New(dialect) and build every query from it.
type DB struct {
	d Dialect
}

// New creates a query factory bound to d.
func New(d Dialect) *DB { return &DB{d: d} }

// Dialect returns the dialect this factory renders for.
func (db *DB) Dialect() Dialect { return db.d }

type joinKind int

const (
	joinInner joinKind = iota
	joinLeft
	joinRight
	joinFull
	joinCross
)

type joinClause struct {
	kind    joinKind
	natural bool
	target  Expr
	on      Expr     // may be nil
	using   []string // non-nil when USING(...) was requested
}

type lockMode int

const (
	lockNone lockMode = iota
	lockForUpdate
	lockForShare
	lockForNoKeyUpdate
	lockForKeyShare
)

type lockWaitMode int

const (
	lockWaitNone lockWaitMode = iota
	lockSkipLocked
	lockNoWait
	lockWaitSeconds
)

// SelectBuilder builds a SELECT statement. Methods mutate the builder and
// return it, so queries can be assembled conditionally.
type SelectBuilder struct {
	db         *DB
	with       []*CTE
	distinct   bool
	distinctOn []Expr
	cols       []Expr
	from       []Expr
	joins      []*joinClause
	where      []Expr
	groupBy    []Expr
	having     []Expr
	windows    []*WindowDef
	orderBy    []Expr
	limit      *uint64
	offset     *uint64
	lockMode   lockMode
	lockWait   lockWaitMode
	lockOf     []any
	lockWaitN  uint32
	withTies   bool
	into       string
}

// Select starts a SELECT with the given projections. Projections may be Field,
// Col, Raw, As(...), or a string (raw SQL). nil entries are skipped. With no
// projections the query renders SELECT *.
func (db *DB) Select(cols ...any) *SelectBuilder {
	s := &SelectBuilder{db: db}
	s.appendCols(cols...)
	return s
}

// SelectFrom starts a SELECT * FROM t.
func (db *DB) SelectFrom(t any) *SelectBuilder {
	return db.Select().From(t)
}

func (s *SelectBuilder) appendCols(cols ...any) {
	for _, col := range cols {
		if col == nil {
			continue
		}
		e := toExpr(col)
		if e == nil {
			continue
		}
		s.cols = append(s.cols, e)
	}
}

// Columns appends more projections.
func (s *SelectBuilder) Columns(cols ...any) *SelectBuilder {
	s.appendCols(cols...)
	return s
}

// Distinct adds DISTINCT.
func (s *SelectBuilder) Distinct() *SelectBuilder {
	s.distinct = true
	return s
}

// DistinctOn adds DISTINCT ON (exprs...). Native on PostgreSQL only; other
// dialects return *UnsupportedError. Cannot be combined with Distinct().
func (s *SelectBuilder) DistinctOn(exprs ...any) *SelectBuilder {
	s.distinctOn = appendExprs(s.distinctOn, exprs...)
	return s
}

// ForUpdate appends FOR UPDATE after pagination (PostgreSQL, MySQL, Oracle;
// SQLite returns *UnsupportedError).
func (s *SelectBuilder) ForUpdate() *SelectBuilder {
	s.lockMode = lockForUpdate
	return s
}

// ForShare appends FOR SHARE (PostgreSQL, MySQL; Oracle/SQLite return
// *UnsupportedError).
func (s *SelectBuilder) ForShare() *SelectBuilder {
	s.lockMode = lockForShare
	return s
}

// SkipLocked appends SKIP LOCKED after FOR UPDATE / FOR SHARE.
func (s *SelectBuilder) SkipLocked() *SelectBuilder {
	s.lockWait = lockSkipLocked
	return s
}

// NoWait appends NOWAIT after FOR UPDATE / FOR SHARE.
func (s *SelectBuilder) NoWait() *SelectBuilder {
	s.lockWait = lockNoWait
	return s
}

// ForNoKeyUpdate appends FOR NO KEY UPDATE (PostgreSQL only; other dialects
// return *UnsupportedError).
func (s *SelectBuilder) ForNoKeyUpdate() *SelectBuilder {
	s.lockMode = lockForNoKeyUpdate
	return s
}

// ForKeyShare appends FOR KEY SHARE (PostgreSQL only; other dialects return
// *UnsupportedError).
func (s *SelectBuilder) ForKeyShare() *SelectBuilder {
	s.lockMode = lockForKeyShare
	return s
}

// ForUpdateOf narrows a row lock to the given targets: table names/aliases on
// PostgreSQL and MySQL, columns on Oracle (both take Field/Col values, so
// ForUpdateOf(usersID) renders the table on PostgreSQL and the column on
// Oracle). With no lock mode set it implies ForUpdate(); call it after
// ForNoKeyUpdate/ForKeyShare/ForShare to qualify those modes instead. SQLite
// returns *UnsupportedError.
func (s *SelectBuilder) ForUpdateOf(targets ...any) *SelectBuilder {
	if s.lockMode == lockNone {
		s.lockMode = lockForUpdate
	}
	for _, t := range targets {
		if t != nil {
			s.lockOf = append(s.lockOf, t)
		}
	}
	return s
}

// Wait appends WAIT n (seconds) to the row lock (Oracle only; other dialects
// return *UnsupportedError). Like SkipLocked()/NoWait(), the last wait modifier
// wins, but WAIT is rejected when no lock mode is set.
func (s *SelectBuilder) Wait(seconds uint32) *SelectBuilder {
	s.lockWait = lockWaitSeconds
	s.lockWaitN = seconds
	return s
}

// WithTies appends FETCH FIRST n ROWS WITH TIES instead of LIMIT (PostgreSQL
// 13+, Oracle 12c+; other dialects return *UnsupportedError). Requires both
// Limit() and OrderBy(), and cannot be combined with row locking: Oracle
// rejects that combination, so squill rejects it for every dialect rather than
// emitting SQL one dialect silently approximates.
func (s *SelectBuilder) WithTies() *SelectBuilder {
	s.withTies = true
	return s
}

// Into selects into a new table instead of returning rows:
// SELECT "a" INTO "new_table" FROM ... (PostgreSQL only; other dialects return
// *UnsupportedError, FeatureSelectInto). MySQL's INTO OUTFILE/variables and
// Oracle PL/SQL SELECT INTO are different constructs and stay out of scope.
func (s *SelectBuilder) Into(table string) *SelectBuilder {
	s.into = table
	return s
}

// From adds tables or subqueries to the FROM clause.
func (s *SelectBuilder) From(tables ...any) *SelectBuilder {
	for _, t := range tables {
		if t == nil {
			continue
		}
		e := toExpr(t)
		if e == nil {
			continue
		}
		s.from = append(s.from, e)
	}
	return s
}

// With attaches common table expressions declared by DB.With / DB.WithRecursive.
func (s *SelectBuilder) With(ctes ...*CTE) *SelectBuilder {
	for _, cte := range ctes {
		if cte != nil {
			s.with = append(s.with, cte)
		}
	}
	return s
}

// Where adds conditions; multiple calls and arguments are ANDed together.
func (s *SelectBuilder) Where(conds ...any) *SelectBuilder {
	s.where = appendConds(s.where, conds...)
	return s
}

// GroupBy adds GROUP BY expressions.
func (s *SelectBuilder) GroupBy(exprs ...any) *SelectBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			s.groupBy = append(s.groupBy, x)
		}
	}
	return s
}

// Having adds HAVING conditions (ANDed).
func (s *SelectBuilder) Having(conds ...any) *SelectBuilder {
	s.having = appendConds(s.having, conds...)
	return s
}

// Window attaches named window definitions to the SELECT WINDOW clause:
//
//	w := squill.Window("w", squill.PartitionBy(UsersActive))
//	pg.Default.Select(squill.RowNumber().OverNamed("w")).From(Users).Window(w)
//
// The clause renders after HAVING and before ORDER BY. Native on PostgreSQL,
// MySQL, SQLite and Oracle 12c+; Oracle 11g returns *UnsupportedError
// (FeatureNamedWindow).
func (s *SelectBuilder) Window(defs ...*WindowDef) *SelectBuilder {
	for _, d := range defs {
		if d != nil {
			s.windows = append(s.windows, d)
		}
	}
	return s
}

// OrderBy adds ORDER BY terms. Use Asc/Desc for explicit direction.
func (s *SelectBuilder) OrderBy(terms ...any) *SelectBuilder {
	for _, t := range terms {
		if t == nil {
			continue
		}
		if x := toExpr(t); x != nil {
			s.orderBy = append(s.orderBy, x)
		}
	}
	return s
}

// Limit sets LIMIT.
func (s *SelectBuilder) Limit(n uint64) *SelectBuilder {
	s.limit = &n
	return s
}

// Offset sets OFFSET.
func (s *SelectBuilder) Offset(n uint64) *SelectBuilder {
	s.offset = &n
	return s
}

func (s *SelectBuilder) addJoin(kind joinKind, target any, on ...any) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	s.joins = append(s.joins, &joinClause{kind: kind, target: e, on: And(on...)})
	return s
}

// InnerJoin adds an INNER JOIN ... ON ... clause.
func (s *SelectBuilder) InnerJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinInner, target, on...)
}

// LeftJoin adds a LEFT JOIN ... ON ... clause.
func (s *SelectBuilder) LeftJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinLeft, target, on...)
}

// RightJoin adds a RIGHT JOIN ... ON ... clause.
func (s *SelectBuilder) RightJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinRight, target, on...)
}

// FullJoin adds a FULL OUTER JOIN ... ON ... clause.
func (s *SelectBuilder) FullJoin(target any, on ...any) *SelectBuilder {
	return s.addJoin(joinFull, target, on...)
}

// CrossJoin adds a CROSS JOIN target clause.
func (s *SelectBuilder) CrossJoin(target any) *SelectBuilder {
	return s.addJoin(joinCross, target)
}

func (s *SelectBuilder) addJoinUsing(kind joinKind, target any, cols ...string) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	using := make([]string, len(cols))
	copy(using, cols)
	s.joins = append(s.joins, &joinClause{kind: kind, target: e, using: using})
	return s
}

func (s *SelectBuilder) addNaturalJoin(kind joinKind, target any) *SelectBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	s.joins = append(s.joins, &joinClause{kind: kind, natural: true, target: e})
	return s
}

// InnerJoinUsing adds INNER JOIN target USING (cols...). Column names are
// quoted identifiers; USING requires at least one column at ToSQL time.
func (s *SelectBuilder) InnerJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinInner, target, cols...)
}

// LeftJoinUsing adds LEFT JOIN target USING (cols...).
func (s *SelectBuilder) LeftJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinLeft, target, cols...)
}

// RightJoinUsing adds RIGHT JOIN target USING (cols...) (dialect support as
// RightJoin: FeatureRightJoin).
func (s *SelectBuilder) RightJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinRight, target, cols...)
}

// FullJoinUsing adds FULL OUTER JOIN target USING (cols...) (dialect support as
// FullJoin: FeatureFullJoin).
func (s *SelectBuilder) FullJoinUsing(target any, cols ...string) *SelectBuilder {
	return s.addJoinUsing(joinFull, target, cols...)
}

// NaturalJoin adds NATURAL INNER JOIN target (joins on all same-named columns;
// no ON/USING clause is emitted). Supported by all built-in dialects.
func (s *SelectBuilder) NaturalJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinInner, target)
}

// NaturalLeftJoin adds NATURAL LEFT JOIN target.
func (s *SelectBuilder) NaturalLeftJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinLeft, target)
}

// NaturalRightJoin adds NATURAL RIGHT JOIN target (FeatureRightJoin).
func (s *SelectBuilder) NaturalRightJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinRight, target)
}

// NaturalFullJoin adds NATURAL FULL OUTER JOIN target (FeatureFullJoin).
func (s *SelectBuilder) NaturalFullJoin(target any) *SelectBuilder {
	return s.addNaturalJoin(joinFull, target)
}

// ToSQL renders the query for the factory's dialect.
func (s *SelectBuilder) ToSQL() (string, []any, error) {
	return render(s.db.d, s)
}

func (s *SelectBuilder) writeSQL(c *ctx) {
	if s.withTies {
		// Gate on the dialect first: an unsupported request must surface as
		// *UnsupportedError, not as a WITH TIES validation error.
		switch {
		case !c.d.Supports(FeatureFetchWithTies):
			c.unsupported(FeatureFetchWithTies)
			return
		case s.limit == nil:
			c.fail(errors.New("squill: WithTies() requires Limit()"))
			return
		case len(s.orderBy) == 0:
			c.fail(errors.New("squill: WithTies() requires OrderBy()"))
			return
		case s.lockMode != lockNone:
			c.fail(errors.New("squill: WithTies() cannot be combined with row locking"))
			return
		}
	}
	switch {
	case s.limit == nil && s.offset == nil:
		s.writeCore(c)
	case s.withTies:
		c.writePaginatedTies(s.limit, s.offset, s.writeCore)
	default:
		c.writePaginated(s.limit, s.offset, s.writeCore)
	}
	if c.err == nil {
		s.writeLock(c)
	}
}

// writeLock appends row-locking clauses after pagination.
func (s *SelectBuilder) writeLock(c *ctx) {
	// Feature gates run before clause validation so an unsupported request is
	// reported as *UnsupportedError for the most specific feature requested.
	if s.lockWait == lockWaitSeconds && !c.d.Supports(FeatureLockWait) {
		c.unsupported(FeatureLockWait)
		return
	}
	if len(s.lockOf) > 0 && !c.d.Supports(FeatureLockOf) {
		c.unsupported(FeatureLockOf)
		return
	}
	if s.lockMode == lockNone {
		if s.lockWait != lockWaitNone {
			c.fail(errors.New("squill: SkipLocked()/NoWait()/Wait() require ForUpdate() or ForShare()"))
		}
		return
	}
	switch s.lockMode {
	case lockForUpdate:
		if !c.d.Supports(FeatureForUpdate) {
			c.unsupported(FeatureForUpdate)
			return
		}
		c.write(" FOR UPDATE")
	case lockForShare:
		if !c.d.Supports(FeatureForShare) {
			c.unsupported(FeatureForShare)
			return
		}
		c.write(" FOR SHARE")
	case lockForNoKeyUpdate:
		if !c.d.Supports(FeatureForNoKeyUpdate) {
			c.unsupported(FeatureForNoKeyUpdate)
			return
		}
		c.write(" FOR NO KEY UPDATE")
	case lockForKeyShare:
		if !c.d.Supports(FeatureForKeyShare) {
			c.unsupported(FeatureForKeyShare)
			return
		}
		c.write(" FOR KEY SHARE")
	}
	if len(s.lockOf) > 0 {
		s.writeLockOf(c)
		if c.err != nil {
			return
		}
	}
	switch s.lockWait {
	case lockSkipLocked:
		if !c.d.Supports(FeatureSkipLocked) {
			c.unsupported(FeatureSkipLocked)
			return
		}
		c.write(" SKIP LOCKED")
	case lockNoWait:
		if !c.d.Supports(FeatureNoWait) {
			c.unsupported(FeatureNoWait)
			return
		}
		c.write(" NOWAIT")
	case lockWaitSeconds:
		c.write(" WAIT ")
		c.write(strconv.FormatUint(uint64(s.lockWaitN), 10))
	}
}

// lockTarget is one resolved FOR UPDATE OF entry: a table, a column, or both
// (a Field/Col knows its table).
type lockTarget struct {
	table *Table
	col   string
}

// exprNodeProvider exposes a typed value's AST node without knowing T.
type exprNodeProvider interface{ exprNode() Expr }

// resolveLockTarget accepts the shapes ForUpdateOf documents: *Table, Table,
// Col, and any Field[T]/Value[T] wrapping a column.
func resolveLockTarget(v any) (lockTarget, bool) {
	switch x := v.(type) {
	case *Table:
		if x == nil || x.name == "" {
			return lockTarget{}, false
		}
		return lockTarget{table: x}, true
	case Table:
		if x.name == "" {
			return lockTarget{}, false
		}
		return lockTarget{table: &x}, true
	case Col:
		if x.name == "" {
			return lockTarget{}, false
		}
		return lockTarget{table: x.table, col: x.name}, true
	case exprNodeProvider:
		switch n := x.exprNode().(type) {
		case columnNode:
			if n.name == "" {
				return lockTarget{}, false
			}
			return lockTarget{table: n.table, col: n.name}, true
		case Col:
			if n.name == "" {
				return lockTarget{}, false
			}
			return lockTarget{table: n.table, col: n.name}, true
		}
	}
	return lockTarget{}, false
}

// writeLockOf renders " OF target, ..." after the lock mode keyword. Which
// target form is valid is dialect data (lockOfTables/lockOfColumns), so the
// same builder call works on PostgreSQL/MySQL and Oracle.
func (s *SelectBuilder) writeLockOf(c *ctx) {
	style := lockOfNone
	if st, ok := c.d.(lockOfStyler); ok {
		style = st.lockOfTargetStyle()
	}
	switch style {
	case lockOfTables:
		c.write(" OF ")
		for i, raw := range s.lockOf {
			lt, ok := resolveLockTarget(raw)
			if !ok || lt.table == nil {
				c.fail(fmt.Errorf("squill: ForUpdateOf() target %T is not a table, column or field", raw))
				return
			}
			if i > 0 {
				c.write(", ")
			}
			// PostgreSQL and MySQL take unqualified relation names/aliases
			// here (PostgreSQL: "must specify unqualified relation names").
			c.ident(lt.table.ref())
		}
	case lockOfColumns:
		c.write(" OF ")
		for i, raw := range s.lockOf {
			lt, ok := resolveLockTarget(raw)
			if !ok || lt.col == "" {
				c.fail(fmt.Errorf("squill: ForUpdateOf() on %s takes columns (Field/Col), got %T", c.d.Name(), raw))
				return
			}
			if i > 0 {
				c.write(", ")
			}
			// Oracle takes [table.]column and rejects schema-qualified names
			// (ORA-00904), so the table part is the alias/name only.
			if lt.table != nil && lt.table.ref() != "" {
				c.ident(lt.table.ref())
				c.writeByte('.')
			}
			c.ident(lt.col)
		}
	default:
		c.unsupported(FeatureLockOf)
	}
}

func (s *SelectBuilder) writeCore(c *ctx) {
	writeWith(c, s.with)

	c.write("SELECT ")
	if len(s.distinctOn) > 0 {
		if s.distinct {
			c.fail(errors.New("squill: Select cannot combine Distinct() and DistinctOn()"))
			return
		}
		if !c.d.Supports(FeatureDistinctOn) {
			c.unsupported(FeatureDistinctOn)
			return
		}
		c.write("DISTINCT ON (")
		writeExprList(c, s.distinctOn)
		c.write(") ")
	} else if s.distinct {
		c.write("DISTINCT ")
	}
	if len(s.cols) == 0 {
		c.write("*")
	} else {
		for i, col := range s.cols {
			if i > 0 {
				c.write(", ")
			}
			col.writeSQL(c)
		}
	}

	if s.into != "" {
		if !c.d.Supports(FeatureSelectInto) {
			c.unsupported(FeatureSelectInto)
			return
		}
		c.write(" INTO ")
		writeQualifiedIdent(c, s.into)
	}

	if len(s.from) > 0 {
		c.write(" FROM ")
		for i, f := range s.from {
			if i > 0 {
				c.write(", ")
			}
			f.writeSQL(c)
		}
	}

	for _, j := range s.joins {
		s.writeJoin(c, j)
	}

	if len(s.where) > 0 {
		c.write(" WHERE ")
		writeCondList(c, s.where)
	}
	if len(s.groupBy) > 0 {
		c.write(" GROUP BY ")
		for i, g := range s.groupBy {
			if i > 0 {
				c.write(", ")
			}
			g.writeSQL(c)
		}
	}
	if len(s.having) > 0 {
		c.write(" HAVING ")
		writeCondList(c, s.having)
	}
	if len(s.windows) > 0 {
		if !c.d.Supports(FeatureNamedWindow) {
			c.unsupported(FeatureNamedWindow)
			return
		}
		c.write(" WINDOW ")
		for i, w := range s.windows {
			if i > 0 {
				c.write(", ")
			}
			w.writeSQL(c)
			if c.err != nil {
				return
			}
		}
	}
	if len(s.orderBy) > 0 {
		c.write(" ORDER BY ")
		for i, o := range s.orderBy {
			if i > 0 {
				c.write(", ")
			}
			o.writeSQL(c)
		}
	}
}

func writeCondList(c *ctx, conds []Expr) {
	for i, cond := range conds {
		if i > 0 {
			c.write(" AND ")
		}
		cond.writeSQL(c)
	}
}

func (s *SelectBuilder) writeJoin(c *ctx, j *joinClause) {
	if j.natural {
		c.write(" NATURAL ")
	} else {
		c.writeByte(' ')
	}
	switch j.kind {
	case joinInner:
		c.write("INNER JOIN ")
	case joinLeft:
		c.write("LEFT JOIN ")
	case joinRight:
		if !c.d.Supports(FeatureRightJoin) {
			c.unsupported(FeatureRightJoin)
			return
		}
		c.write("RIGHT JOIN ")
	case joinFull:
		if !c.d.Supports(FeatureFullJoin) {
			c.unsupported(FeatureFullJoin)
			return
		}
		c.write("FULL OUTER JOIN ")
	case joinCross:
		c.write("CROSS JOIN ")
	}
	j.target.writeSQL(c)
	if j.on != nil {
		c.write(" ON ")
		j.on.writeSQL(c)
	}
	if j.using != nil {
		if len(j.using) == 0 {
			c.fail(errors.New("squill: JOIN ... USING requires at least one column"))
			return
		}
		c.write(" USING (")
		writeIdentList(c, j.using)
		c.writeByte(')')
	}
}
