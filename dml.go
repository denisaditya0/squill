package squill

import (
	"errors"
	"fmt"
)

// ---------- INSERT ----------

// InsertBuilder builds INSERT INTO ... VALUES ..., with optional WITH prefix,
// upsert clause (OnConflict) and RETURNING clause.
type InsertBuilder struct {
	db            *DB
	with          []*CTE
	into          Expr
	cols          []string
	rows          [][]Expr
	returning     []Expr
	upsert        *upsertClause
	updateWhere   []Expr
	fromSelect    Expr
	defaultValues bool
	ignore        bool
	replace       bool
	err           error // build-time error from typed row/conflict helpers
}

// InsertInto starts an INSERT INTO t.
func (db *DB) InsertInto(t any) *InsertBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &InsertBuilder{db: db, into: e}
}

// ReplaceInto starts a MySQL REPLACE INTO t / SQLite INSERT OR REPLACE INTO t
// statement (delete-then-insert semantics). PostgreSQL and Oracle return
// *UnsupportedError (FeatureReplaceInto); use OnConflict/DoUpdate there.
func (db *DB) ReplaceInto(t any) *InsertBuilder {
	b := db.InsertInto(t)
	b.replace = true
	return b
}

// Ignore makes the insert ignore conflicting rows: INSERT IGNORE INTO (MySQL)
// or INSERT OR IGNORE INTO (SQLite). PostgreSQL/PostgreSQL have no such
// modifier (use OnConflict/DoNothing) and return *UnsupportedError
// (FeatureInsertIgnore). Cannot be combined with ReplaceInto/OnConflict.
func (b *InsertBuilder) Ignore() *InsertBuilder {
	b.ignore = true
	return b
}

// Columns sets the target column list.
func (b *InsertBuilder) Columns(cols ...string) *InsertBuilder {
	b.cols = append(b.cols, cols...)
	return b
}

// Values adds one row. Non-Expr values are bound as parameters, so strings are
// values here, not SQL; pass Raw(...) for an expression.
func (b *InsertBuilder) Values(vals ...any) *InsertBuilder {
	row := make([]Expr, len(vals))
	for i, v := range vals {
		row[i] = toValueExpr(v)
	}
	b.rows = append(b.rows, row)
	return b
}

// FromSelect renders INSERT INTO t [(cols)] SELECT ... instead of VALUES(...).
// Cannot be combined with Values() or OnConflict().
func (b *InsertBuilder) FromSelect(q any) *InsertBuilder {
	e := toExpr(q)
	if e == nil {
		e = invalidExpr{q}
	}
	b.fromSelect = e
	return b
}

// DefaultValues renders INSERT INTO t DEFAULT VALUES (all columns get their
// defaults). Native on PostgreSQL/SQLite, emulated on MySQL as
// INSERT INTO t () VALUES (); Oracle returns *UnsupportedError
// (FeatureDefaultValues). Cannot be combined with Columns, Values, FromSelect
// or OnConflict.
func (b *InsertBuilder) DefaultValues() *InsertBuilder {
	b.defaultValues = true
	return b
}

// Where adds a condition to the upsert update: on PostgreSQL/SQLite it
// renders ON CONFLICT ... DO UPDATE SET ... WHERE ..., and on Oracle the MERGE
// WHEN MATCHED THEN UPDATE SET ... WHERE ... clause. Only valid together with
// OnConflict(...).DoUpdate/DoUpdateSet (MySQL returns *UnsupportedError,
// FeatureUpsertUpdateWhere; plain inserts or DoNothing fail at ToSQL time).
func (b *InsertBuilder) Where(conds ...any) *InsertBuilder {
	b.updateWhere = appendConds(b.updateWhere, conds...)
	return b
}

// Returning adds a RETURNING clause. Dialects without RETURNING support (MySQL,
// Oracle) return *UnsupportedError at ToSQL time.
func (b *InsertBuilder) Returning(exprs ...any) *InsertBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *InsertBuilder) With(ctes ...*CTE) *InsertBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// Chunked splits a multi-row INSERT into independent statements of at most
// rowsPerChunk rows, each repeating the same column list, so a server bind
// budget can never turn a batch into a rejected statement:
//
//	stmts, err := pg.Default.InsertInto(users).Columns("id", "name").
//		Values(row1, row2).Chunked(500)
//	if err != nil { ... }
//	_, err = exec.ExecBatch(ctx, db, stmts...) // wrap in a transaction to stay atomic
//
// rowsPerChunk <= 0 derives the chunk from the dialect's bind budget
// (maxParams / values per row) and fails closed on a dialect that declares no
// budget, rather than pretending the statement fits. An explicit chunk that
// would exceed the budget is an error naming the maximum, never a silent clamp.
// Derivation counts one bind per value, so an expression that binds more than
// one parameter (`Raw` with args, an emulated NULL-safe comparison) can still
// exceed the budget; that then fails closed at render.
//
// Every chunk is a complete statement, so Ignore/ReplaceInto/OnConflict apply
// per chunk: a conflict spanning two chunks is no longer the server's "a row
// cannot be affected twice by one statement" error, and all-or-nothing needs a
// transaction around ExecBatch. Shapes whose meaning does not survive the split
// fail closed: FromSelect and DefaultValues have no row list, a WITH clause
// would run once per chunk (a data-modifying CTE would run N times), and
// RETURNING would report only the rows of whichever chunk was executed.
func (b *InsertBuilder) Chunked(rowsPerChunk int) ([]Statement, error) {
	switch {
	case b.defaultValues:
		return nil, errors.New("squill: Chunked cannot split DefaultValues (there is no row list)")
	case b.fromSelect != nil:
		return nil, errors.New("squill: Chunked cannot split FromSelect (INSERT ... SELECT has no row list)")
	case len(b.with) > 0:
		return nil, errors.New("squill: Chunked cannot repeat a WITH clause per chunk; stage the CTE result yourself")
	case len(b.returning) > 0:
		return nil, errors.New("squill: Chunked cannot carry RETURNING across chunks; render and execute each chunk to collect the rows")
	case len(b.rows) == 0:
		return nil, errors.New("squill: Chunked requires at least one Values row")
	}
	width := len(b.rows[0])
	if len(b.cols) > 0 && width != len(b.cols) {
		return nil, fmt.Errorf("squill: INSERT row 1 has %d values but %d columns", width, len(b.cols))
	}
	for i, row := range b.rows {
		if len(row) != width {
			return nil, fmt.Errorf("squill: INSERT row %d has %d values but row 1 has %d", i+1, len(row), width)
		}
	}
	if width == 0 {
		return nil, errors.New("squill: Chunked requires at least one value per row")
	}
	maxParams := 0
	if pb, ok := b.db.d.(paramBudget); ok {
		maxParams = pb.maxParams()
	}
	// limit is the largest chunk the dialect accepts, 0 when it declares no
	// budget at all.
	limit := 0
	if maxParams > 0 {
		limit = maxParams / width
		if limit < 1 {
			return nil, fmt.Errorf("squill: one row binds %d parameters, over the %s limit of %d", width, b.db.d.Name(), maxParams)
		}
	}
	switch {
	case rowsPerChunk <= 0 && limit == 0:
		return nil, fmt.Errorf("squill: %s declares no bind budget; pass an explicit rowsPerChunk", b.db.d.Name())
	case rowsPerChunk <= 0:
		rowsPerChunk = limit
	case limit > 0 && rowsPerChunk > limit:
		return nil, fmt.Errorf("squill: %d rows per statement would bind more than the %s limit of %d parameters; pass rowsPerChunk <= %d",
			rowsPerChunk, b.db.d.Name(), maxParams, limit)
	}
	out := make([]Statement, 0, (len(b.rows)-1)/rowsPerChunk+1)
	for lo := 0; lo < len(b.rows); {
		hi := lo + rowsPerChunk
		// A caller-supplied rowsPerChunk may exceed the int headroom; clamp
		// instead of overflowing, and advance by hi so the loop cannot wrap.
		if hi > len(b.rows) || hi < lo {
			hi = len(b.rows)
		}
		chunk := *b
		// Full-slice expression caps the chunk so appending Values to a chunk
		// allocates a new backing array instead of overwriting the next rows;
		// the other mutable clauses are copied so a chunk is independent when
		// type-asserted back to *InsertBuilder.
		chunk.with = cloneCTEs(b.with)
		chunk.cols = append([]string(nil), b.cols...)
		chunk.rows = b.rows[lo:hi:hi]
		chunk.returning = append([]Expr(nil), b.returning...)
		chunk.updateWhere = append([]Expr(nil), b.updateWhere...)
		if b.upsert != nil {
			u := *b.upsert
			u.target = append([]string(nil), b.upsert.target...)
			u.targetWhere = append([]Expr(nil), b.upsert.targetWhere...)
			u.assignments = append([]Assignment(nil), b.upsert.assignments...)
			chunk.upsert = &u
		}
		out = append(out, &chunk)
		lo = hi
	}
	return out, nil
}

// ToSQL renders the statement for the factory's dialect.
func (b *InsertBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the INSERT with bound values inlined as dialect literals.
func (b *InsertBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *InsertBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	if b.err != nil {
		c.fail(b.err)
		return
	}
	if len(b.updateWhere) > 0 && b.upsert == nil {
		c.fail(errors.New("squill: Where on INSERT requires OnConflict(...).DoUpdate/DoUpdateSet"))
		return
	}
	if (b.ignore || b.replace) && b.upsert != nil {
		c.fail(errors.New("squill: Ignore()/ReplaceInto cannot be combined with OnConflict"))
		return
	}
	if b.defaultValues {
		if len(b.rows) > 0 || len(b.cols) > 0 || b.fromSelect != nil || b.upsert != nil {
			c.fail(errors.New("squill: DefaultValues cannot be combined with Columns, Values, FromSelect or OnConflict"))
			return
		}
		if c.d.Support(FeatureDefaultValues) == SupportNone {
			c.unsupported(FeatureDefaultValues)
			return
		}
		writeWith(c, b.with)
		if !b.writeInsertPrefix(c) {
			return
		}
		if c.d.Support(FeatureDefaultValues) == SupportEmulated {
			c.write(" () VALUES ()")
		} else {
			c.write(" DEFAULT VALUES")
		}
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if b.fromSelect != nil {
		if len(b.rows) > 0 {
			c.fail(errors.New("squill: Insert cannot combine Values() and FromSelect()"))
			return
		}
		if b.upsert != nil {
			c.fail(errors.New("squill: upsert with FromSelect() is not supported"))
			return
		}
		writeWith(c, b.with)
		if !b.writeInsertPrefix(c) {
			return
		}
		if len(b.cols) > 0 {
			c.write(" (")
			writeIdentList(c, b.cols)
			c.writeByte(')')
		}
		c.writeByte(' ')
		b.fromSelect.writeSQL(c)
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if len(b.rows) == 0 {
		c.fail(errors.New("squill: INSERT requires at least one Values row"))
		return
	}
	if len(b.cols) > 0 {
		for i, row := range b.rows {
			if len(row) != len(b.cols) {
				c.fail(fmt.Errorf("squill: INSERT row %d has %d values but %d columns", i+1, len(row), len(b.cols)))
				return
			}
		}
	}

	if b.upsert != nil {
		u := b.upsert
		if c.d.Support(FeatureUpsert) == SupportNone {
			c.unsupported(FeatureUpsert)
			return
		}
		if len(b.updateWhere) > 0 {
			if u.doNothing {
				c.fail(errors.New("squill: Where cannot be combined with DoNothing; use DoUpdate/DoUpdateSet"))
				return
			}
			if c.d.Support(FeatureUpsertUpdateWhere) == SupportNone {
				c.unsupported(FeatureUpsertUpdateWhere)
				return
			}
		}
		if u.constraintSet {
			if u.constraint == "" {
				c.fail(errors.New("squill: OnConstraint requires a constraint name"))
				return
			}
			if len(u.target) > 0 {
				c.fail(errors.New("squill: OnConstraint cannot be combined with OnConflict target columns"))
				return
			}
			if c.d.Support(FeatureUpsertOnConstraint) == SupportNone {
				c.unsupported(FeatureUpsertOnConstraint)
				return
			}
		}
		if u.doNothing && !c.d.Supports(FeatureUpsertDoNothing) {
			c.unsupported(FeatureUpsertDoNothing)
			return
		}
		if len(u.targetWhere) > 0 {
			if u.constraintSet {
				c.fail(errors.New("squill: TargetWhere cannot be combined with OnConstraint"))
				return
			}
			if c.d.Support(FeatureUpsertTargetWhere) == SupportNone {
				c.unsupported(FeatureUpsertTargetWhere)
				return
			}
		}
		if !u.doNothing && len(u.assignments) == 0 {
			c.fail(errors.New("squill: upsert DoUpdate requires at least one column or assignment"))
			return
		}
		c.upsertTarget = b.into
		switch c.d.UpsertStyle() {
		case UpsertStyleOnConflict:
			writeWith(c, b.with)
			b.writeInsertHead(c)
			if c.err != nil {
				return
			}
			b.writeUpsertTailOnConflict(c)
		case UpsertStyleOnDuplicateKey:
			writeWith(c, b.with)
			b.writeInsertHead(c)
			if c.err != nil {
				return
			}
			b.writeUpsertTailMySQL(c)
		case UpsertStyleMerge:
			b.writeUpsertMerge(c)
		default:
			c.unsupported(FeatureUpsert)
			return
		}
		if c.err != nil {
			return
		}
		writeReturning(c, b.returning)
		return
	}

	if len(b.rows) > 1 {
		switch c.d.Support(FeatureMultiRowInsert) {
		case SupportNone:
			c.unsupported(FeatureMultiRowInsert)
			return
		case SupportEmulated:
			b.writeInsertAll(c)
			if c.err != nil {
				return
			}
			writeReturning(c, b.returning)
			return
		}
	}

	writeWith(c, b.with)
	b.writeInsertHead(c)
	if c.err != nil {
		return
	}
	writeReturning(c, b.returning)
}

// writeInsertHead renders INSERT INTO table [(cols)] VALUES (...), (...).
func (b *InsertBuilder) writeInsertPrefix(c *ctx) bool {
	ignore, replace := "", ""
	if m, ok := c.d.(insertModifier); ok {
		ignore, replace = m.insertModifierPrefixes()
	}
	switch {
	case b.ignore && b.replace:
		c.fail(errors.New("squill: Ignore() cannot be combined with ReplaceInto"))
		return false
	case b.ignore:
		if !c.d.Supports(FeatureInsertIgnore) || ignore == "" {
			c.unsupported(FeatureInsertIgnore)
			return false
		}
		c.write(ignore)
	case b.replace:
		if !c.d.Supports(FeatureReplaceInto) || replace == "" {
			c.unsupported(FeatureReplaceInto)
			return false
		}
		c.write(replace)
	default:
		c.write("INSERT INTO")
	}
	c.writeByte(' ')
	b.into.writeSQL(c)
	return c.err == nil
}

func (b *InsertBuilder) writeInsertHead(c *ctx) {
	if !b.writeInsertPrefix(c) {
		return
	}
	if len(b.cols) > 0 {
		c.write(" (")
		writeIdentList(c, b.cols)
		c.writeByte(')')
	}
	c.write(" VALUES ")
	// Size the arg slice from the row shape instead of walking every value: the
	// common case is rectangular rows where one bind per value dominates, and
	// append grows the remainder when an expression binds more.
	if n := len(b.rows); n > 0 {
		c.reserveArgs(n * len(b.rows[0]))
	}
	for i, row := range b.rows {
		if i > 0 {
			c.write(", ")
		}
		c.writeByte('(')
		for j, v := range row {
			if j > 0 {
				c.write(", ")
			}
			v.writeSQL(c)
		}
		c.writeByte(')')
	}
}

// ---------- UPDATE ----------

// UpdateBuilder builds UPDATE ... SET ... WHERE ..., with optional WITH prefix
// and RETURNING clause.
type UpdateBuilder struct {
	db        *DB
	with      []*CTE
	table     Expr
	joins     []*joinClause
	sets      []Assignment
	from      []Expr
	where     []Expr
	returning []Expr
}

// Update starts an UPDATE t.
func (db *DB) Update(t any) *UpdateBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &UpdateBuilder{db: db, table: e}
}

// Set adds col = value. Non-Expr values are bound as parameters; pass Raw(...)
// for expressions such as credits + 1.
func (b *UpdateBuilder) Set(col string, val any) *UpdateBuilder {
	b.sets = append(b.sets, Assignment{col: col, val: toValueExpr(val)})
	return b
}

// Join adds a multi-table UPDATE ... JOIN (MySQL only): UPDATE users JOIN
// orders ON ... SET ... . PostgreSQL/SQLite use Update.From; other dialects
// return *UnsupportedError (FeatureUpdateJoin). Set column names may be
// table-qualified (e.g. Set("users.name", ...)) and are quoted per part.
func (b *UpdateBuilder) Join(target any, on ...any) *UpdateBuilder {
	e := toExpr(target)
	if e == nil {
		e = invalidExpr{target}
	}
	b.joins = append(b.joins, &joinClause{kind: joinInner, target: e, on: And(on...)})
	return b
}

// From adds UPDATE ... FROM tables (PostgreSQL, SQLite). MySQL and Oracle
// return *UnsupportedError (FeatureUpdateFrom).
func (b *UpdateBuilder) From(tables ...any) *UpdateBuilder {
	b.from = appendExprs(b.from, tables...)
	return b
}

// Where adds conditions (ANDed, nil skipped).
func (b *UpdateBuilder) Where(conds ...any) *UpdateBuilder {
	b.where = appendConds(b.where, conds...)
	return b
}

// Returning adds a RETURNING clause.
func (b *UpdateBuilder) Returning(exprs ...any) *UpdateBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *UpdateBuilder) With(ctes ...*CTE) *UpdateBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *UpdateBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the UPDATE with bound values inlined as dialect literals.
func (b *UpdateBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *UpdateBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	writeWith(c, b.with)
	c.write("UPDATE ")
	b.table.writeSQL(c)
	if len(b.joins) > 0 {
		if !c.d.Supports(FeatureUpdateJoin) {
			c.unsupported(FeatureUpdateJoin)
			return
		}
		for _, j := range b.joins {
			c.write(" JOIN ")
			j.target.writeSQL(c)
			if j.on != nil {
				c.write(" ON ")
				j.on.writeSQL(c)
			}
		}
	}
	if len(b.sets) == 0 {
		c.fail(errors.New("squill: UPDATE requires at least one Set"))
		return
	}
	c.write(" SET ")
	for i, s := range b.sets {
		if s.err != nil {
			c.fail(s.err)
			return
		}
		if s.col == "" {
			c.fail(errors.New("squill: assignment requires a column name"))
			return
		}
		if i > 0 {
			c.write(", ")
		}
		// A typed assignment keeps the source table: with MySQL's multi-table
		// UPDATE ... JOIN the column must be table-qualified; single-table
		// updates render the same unqualified column as Set(f.Name(), v).
		if len(b.joins) > 0 && s.tbl != nil && s.tbl.ref() != "" {
			s.tbl.writeTableRef(c)
			c.writeByte('.')
			c.ident(s.col)
		} else {
			writeColumnIdent(c, s.col)
		}
		c.write(" = ")
		s.val.writeSQL(c)
		if c.err != nil {
			return
		}
	}
	if len(b.from) > 0 {
		if !c.d.Supports(FeatureUpdateFrom) {
			c.unsupported(FeatureUpdateFrom)
			return
		}
		c.write(" FROM ")
		writeExprList(c, b.from)
	}
	if len(b.where) > 0 {
		writeCondClause(c, " WHERE ", b.where)
	}
	writeReturning(c, b.returning)
}

// ---------- DELETE ----------

// DeleteBuilder builds DELETE FROM ... WHERE ..., with optional WITH prefix and
// RETURNING clause.
type DeleteBuilder struct {
	db        *DB
	with      []*CTE
	from      Expr
	using     []Expr
	where     []Expr
	returning []Expr
}

// DeleteFrom starts a DELETE FROM t.
func (db *DB) DeleteFrom(t any) *DeleteBuilder {
	e := toExpr(t)
	if e == nil {
		e = invalidExpr{t}
	}
	return &DeleteBuilder{db: db, from: e}
}

// Using adds DELETE ... USING tables (PostgreSQL only; other dialects return
// *UnsupportedError, FeatureDeleteUsing).
func (b *DeleteBuilder) Using(tables ...any) *DeleteBuilder {
	b.using = appendExprs(b.using, tables...)
	return b
}

// Where adds conditions (ANDed, nil skipped).
func (b *DeleteBuilder) Where(conds ...any) *DeleteBuilder {
	b.where = appendConds(b.where, conds...)
	return b
}

// Returning adds a RETURNING clause.
func (b *DeleteBuilder) Returning(exprs ...any) *DeleteBuilder {
	for _, e := range exprs {
		if e == nil {
			continue
		}
		if x := toExpr(e); x != nil {
			b.returning = append(b.returning, x)
		}
	}
	return b
}

// With attaches common table expressions.
func (b *DeleteBuilder) With(ctes ...*CTE) *DeleteBuilder {
	for _, cte := range ctes {
		if cte != nil {
			b.with = append(b.with, cte)
		}
	}
	return b
}

// ToSQL renders the statement for the factory's dialect.
func (b *DeleteBuilder) ToSQL() (string, []any, error) {
	return renderWith(b.db, b)
}

// ToRawSQL renders the DELETE with bound values inlined as dialect literals.
func (b *DeleteBuilder) ToRawSQL() (string, error) {
	return renderLiteralWith(b.db, b)
}

func (b *DeleteBuilder) writeSQL(c *ctx) {
	if !c.checkStatementOrigin(b.db) {
		return
	}
	writeWith(c, b.with)
	c.write("DELETE FROM ")
	b.from.writeSQL(c)
	if len(b.using) > 0 {
		if !c.d.Supports(FeatureDeleteUsing) {
			c.unsupported(FeatureDeleteUsing)
			return
		}
		c.write(" USING ")
		writeExprList(c, b.using)
	}
	if len(b.where) > 0 {
		writeCondClause(c, " WHERE ", b.where)
	}
	writeReturning(c, b.returning)
}

func writeReturning(c *ctx, returning []Expr) {
	if len(returning) == 0 {
		return
	}
	if !c.d.Supports(FeatureReturning) {
		c.unsupported(FeatureReturning)
		return
	}
	c.write(" RETURNING ")
	c.unqualified = true
	for i, e := range returning {
		if i > 0 {
			c.write(", ")
		}
		e.writeSQL(c)
	}
	c.unqualified = false
}

// writeColumnIdent quotes a column identifier; a single dotted path
// ("table"."col") is quoted per part so table-qualified columns work in
// UPDATE ... JOIN statements.
func writeColumnIdent(c *ctx, name string) {
	writeQualifiedIdent(c, name)
}
