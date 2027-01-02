package schema

import (
	"fmt"
	"strings"
)

// SQLParser parses raw SQL (SELECT, INSERT, UPDATE, DELETE, VALUES, WITH/CTE)
// into a squill AST. Errors carry 1-based line:column positions. Anything outside
// the supported safe subset fails closed with a positioned error.
type SQLParser struct {
	src  []byte
	toks []sqlToken
	pos  int
}

// ParseSQL parses a single SQL statement or a CTE-prefixed statement from src.
func ParseSQL(src []byte) (SQLStmt, error) {
	toks, err := lexSQL(src)
	if err != nil {
		return nil, err
	}
	p := &SQLParser{src: src, toks: toks}
	stmt, err := p.parseStmt()
	if err != nil {
		return nil, err
	}
	p.skipSemicolons()
	if p.cur().kind != sqlTokEOF {
		return nil, p.errf(p.cur(), "unexpected trailing token %s", p.cur().describe())
	}
	return stmt, nil
}

func (p *SQLParser) cur() sqlToken {
	if p.pos >= len(p.toks) {
		return p.toks[len(p.toks)-1]
	}
	return p.toks[p.pos]
}

func (p *SQLParser) next() sqlToken {
	t := p.cur()
	if t.kind != sqlTokEOF {
		p.pos++
	}
	return t
}

func (p *SQLParser) atWord(w string) bool {
	t := p.cur()
	return t.kind == sqlTokWord && strings.EqualFold(t.text, w)
}

func (p *SQLParser) atPunct(s string) bool {
	t := p.cur()
	return t.kind == sqlTokPunct && t.text == s
}

func (p *SQLParser) acceptWord(w string) bool {
	if p.atWord(w) {
		p.pos++
		return true
	}
	return false
}

func (p *SQLParser) acceptPunct(s string) bool {
	if p.atPunct(s) {
		p.pos++
		return true
	}
	return false
}

func (p *SQLParser) expectWord(w string) (sqlToken, error) {
	t := p.cur()
	if t.kind == sqlTokWord && strings.EqualFold(t.text, w) {
		p.pos++
		return t, nil
	}
	return t, p.errf(t, "expected %q, got %s", w, t.describe())
}

func (p *SQLParser) expectPunct(s string) error {
	t := p.cur()
	if !p.atPunct(s) {
		return p.errf(t, "expected %q, got %s", s, t.describe())
	}
	p.pos++
	return nil
}

func (p *SQLParser) errf(t sqlToken, format string, args ...any) error {
	return fmt.Errorf("%d:%d: %s", t.line, t.col, fmt.Sprintf(format, args...))
}

func (p *SQLParser) skipSemicolons() {
	for p.acceptPunct(";") {
	}
}

func (p *SQLParser) parseStmt() (SQLStmt, error) {
	p.skipSemicolons()
	var with []WithClause
	if p.acceptWord("with") {
		recursive := p.acceptWord("recursive")
		for {
			identTok := p.cur()
			name, err := p.ident()
			if err != nil {
				return nil, err
			}
			_ = identTok
			var cols []string
			if p.acceptPunct("(") {
				for {
					c, err := p.ident()
					if err != nil {
						return nil, err
					}
					cols = append(cols, c)
					if p.acceptPunct(")") {
						break
					}
					if err := p.expectPunct(","); err != nil {
						return nil, err
					}
				}
			}
			if _, err := p.expectWord("as"); err != nil {
				return nil, err
			}
			var mat *bool
			if p.acceptWord("not") {
				if _, err := p.expectWord("materialized"); err != nil {
					return nil, err
				}
				b := false
				mat = &b
			} else if p.acceptWord("materialized") {
				b := true
				mat = &b
			}
			if err := p.expectPunct("("); err != nil {
				return nil, err
			}
			sub, err := p.parseStmtCore()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			with = append(with, WithClause{
				Name:         name,
				Columns:      cols,
				Query:        sub,
				Recursive:    recursive,
				Materialized: mat,
			})
			if !p.acceptPunct(",") {
				break
			}
		}
	}
	stmt, err := p.parseStmtCore()
	if err != nil {
		return nil, err
	}
	// Attach WITH if present
	if len(with) > 0 {
		switch s := stmt.(type) {
		case *SelectStmt:
			s.With = with
		case *InsertStmt:
			s.With = with
		case *UpdateStmt:
			s.With = with
		case *DeleteStmt:
			s.With = with
		default:
			return nil, p.errf(p.cur(), "WITH clause not supported for statement type")
		}
	}
	return stmt, nil
}

func (p *SQLParser) parseStmtCore() (SQLStmt, error) {
	p.skipSemicolons()
	if p.acceptWord("select") {
		return p.parseSelectRest(false, nil)
	}
	if p.acceptWord("values") {
		return p.parseValues()
	}
	if p.acceptWord("replace") {
		return p.parseInsert()
	}
	if p.acceptWord("insert") {
		return p.parseInsert()
	}
	if p.acceptWord("update") {
		return p.parseUpdate()
	}
	if p.acceptWord("delete") {
		return p.parseDelete()
	}
	return nil, p.errf(p.cur(), "unsupported statement starting with %s", p.cur().describe())
}

func (p *SQLParser) ident() (string, error) {
	t := p.cur()
	switch t.kind {
	case sqlTokWord, sqlTokIdent:
		p.pos++
		return t.text, nil
	default:
		return "", p.errf(t, "expected identifier, got %s", t.describe())
	}
}

// ---------------------------------------------------------
// SELECT parser
// ---------------------------------------------------------
func (p *SQLParser) parseSelectRest(distinct bool, distinctOn []Expr) (SQLStmt, error) {
	if distinct {
		// already handled
	} else if p.acceptWord("distinct") {
		distinct = true
		if p.acceptWord("on") {
			if err := p.expectPunct("("); err != nil {
				return nil, err
			}
			for {
				e, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				distinctOn = append(distinctOn, e)
				if p.acceptPunct(")") {
					break
				}
				if err := p.expectPunct(","); err != nil {
					return nil, err
				}
			}
		}
	}

	var projections []Projection
	for {
		// Check if we hit FROM or end
		if p.atWord("from") || p.cur().kind == sqlTokEOF || p.atPunct(")") || p.atPunct(";") {
			if len(projections) == 0 && !p.atWord("from") {
				return nil, p.errf(p.cur(), "expected projection expression")
			}
			break
		}
		// Bare * or t.* projections.
		if p.acceptPunct("*") {
			projections = append(projections, Projection{Star: true})
			if !p.acceptPunct(",") {
				break
			}
			continue
		}
		if p.cur().kind == sqlTokWord || p.cur().kind == sqlTokIdent {
			// Lookahead: word '.' '*' => table-star.
			if p.pos+2 < len(p.toks) && p.toks[p.pos+1].kind == sqlTokPunct && p.toks[p.pos+1].text == "." &&
				p.toks[p.pos+2].kind == sqlTokPunct && p.toks[p.pos+2].text == "*" {
				tbl := p.next().text
				p.pos += 2 // consume '.' and '*'
				projections = append(projections, Projection{Star: true, Table: tbl})
				if !p.acceptPunct(",") {
					break
				}
				continue
			}
		}
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		alias := ""
		if p.acceptWord("as") {
			a, err := p.ident()
			if err != nil {
				return nil, err
			}
			alias = a
		} else if p.cur().kind == sqlTokWord && !isKeyword(p.cur().text) {
			alias = p.next().text
		}
		projections = append(projections, Projection{Expr: e, Alias: alias})
		if !p.acceptPunct(",") {
			break
		}
	}

	var from []FromItem
	if p.acceptWord("from") {
		for {
			item, err := p.parseFromItem()
			if err != nil {
				return nil, err
			}
			from = append(from, item)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	// JOIN clauses (INNER/LEFT/RIGHT/FULL/CROSS, LATERAL, ON/USING).
	var joins []JoinClause
	for {
		var kind string
		if p.acceptWord("inner") {
			kind = "INNER"
		} else if p.acceptWord("left") {
			p.acceptWord("outer")
			kind = "LEFT"
		} else if p.acceptWord("right") {
			p.acceptWord("outer")
			kind = "RIGHT"
		} else if p.acceptWord("full") {
			p.acceptWord("outer")
			kind = "FULL"
		} else if p.acceptWord("cross") {
			kind = "CROSS"
		} else if p.acceptWord("natural") {
			if p.acceptWord("left") {
				kind = "NATURAL LEFT"
			} else if p.acceptWord("right") {
				kind = "NATURAL RIGHT"
			} else if p.acceptWord("full") {
				kind = "NATURAL FULL"
			} else {
				kind = "NATURAL"
			}
		} else if p.atWord("join") {
			kind = "INNER"
		} else {
			break
		}
		if _, err := p.expectWord("join"); err != nil {
			return nil, err
		}
		target, err := p.parseFromItem()
		if err != nil {
			return nil, err
		}
		jc := JoinClause{Kind: kind, Target: target}
		if p.acceptWord("on") {
			cond, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			jc.On = cond
		} else if p.acceptWord("using") {
			if err := p.expectPunct("("); err != nil {
				return nil, err
			}
			for {
				c, err := p.ident()
				if err != nil {
					return nil, err
				}
				jc.Using = append(jc.Using, c)
				if p.acceptPunct(")") {
					break
				}
				if err := p.expectPunct(","); err != nil {
					return nil, err
				}
			}
		}
		joins = append(joins, jc)
	}

	var where Expr
	if p.acceptWord("where") {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		where = e
	}

	var groupBy []Expr
	if p.acceptWord("group") {
		if _, err := p.expectWord("by"); err != nil {
			return nil, err
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			groupBy = append(groupBy, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	var having Expr
	if p.acceptWord("having") {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		having = e
	}

	var order []OrderTerm
	if p.acceptWord("order") {
		if _, err := p.expectWord("by"); err != nil {
			return nil, err
		}
		for {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			desc := p.acceptWord("desc")
			p.acceptWord("asc")
			nulls := ""
			if p.acceptWord("nulls") {
				if p.acceptWord("first") {
					nulls = "FIRST"
				} else if p.acceptWord("last") {
					nulls = "LAST"
				} else {
					return nil, p.errf(p.cur(), "expected FIRST or LAST after NULLS")
				}
			}
			order = append(order, OrderTerm{Expr: e, Desc: desc, Nulls: nulls})
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	var limit, offset Expr
	if p.acceptWord("limit") {
		if p.acceptWord("ALL") {
			// ignore or handle
		} else {
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			limit = e
		}
	}
	if p.acceptWord("offset") {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		offset = e
	}
	// Also handle LIMIT after OFFSET or OFFSET after LIMIT
	if limit == nil && p.acceptWord("limit") {
		e, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		limit = e
	}

	var locking string
	var lockingOf []string
	var lockingWait string
	if p.acceptWord("for") {
		if p.acceptWord("update") {
			locking = "FOR UPDATE"
		} else if p.acceptWord("share") {
			locking = "FOR SHARE"
		} else {
			return nil, p.errf(p.cur(), "expected UPDATE or SHARE after FOR")
		}
		if p.acceptWord("of") {
			for {
				tbl, err := p.ident()
				if err != nil {
					return nil, err
				}
				lockingOf = append(lockingOf, tbl)
				if !p.acceptPunct(",") {
					break
				}
			}
		}
		if p.acceptWord("skip") {
			if _, err := p.expectWord("locked"); err != nil {
				return nil, err
			}
			lockingWait = "SKIP LOCKED"
		} else if p.acceptWord("nowait") {
			lockingWait = "NOWAIT"
		}
	}

	return &SelectStmt{
		Distinct:    distinct,
		DistinctOn:  distinctOn,
		Projections: projections,
		From:        from,
		Joins:       joins,
		Where:       where,
		GroupBy:     groupBy,
		Having:      having,
		Order:       order,
		Limit:       limit,
		Offset:      offset,
		Locking:     locking,
		LockingOf:   lockingOf,
		LockingWait: lockingWait,
	}, nil
}

func (p *SQLParser) parseFromItem() (FromItem, error) {
	lateral := p.acceptWord("lateral")
	if p.acceptPunct("(") {
		sub, err := p.parseStmt()
		if err != nil {
			return FromItem{}, err
		}
		if err := p.expectPunct(")"); err != nil {
			return FromItem{}, err
		}
		alias := ""
		if p.acceptWord("as") {
			a, err := p.ident()
			if err != nil {
				return FromItem{}, err
			}
			alias = a
		} else if p.cur().kind == sqlTokWord && !isKeyword(p.cur().text) {
			alias = p.next().text
		}
		return FromItem{Sub: sub, Alias: alias, Lateral: lateral}, nil
	}
	name, err := p.ident()
	if err != nil {
		return FromItem{}, err
	}
	// Check for schema qualification: name . name2
	if p.acceptPunct(".") {
		name2, err := p.ident()
		if err != nil {
			return FromItem{}, err
		}
		name = name + "." + name2
	}
	alias := ""
	if p.acceptWord("as") {
		a, err := p.ident()
		if err != nil {
			return FromItem{}, err
		}
		alias = a
	} else if p.cur().kind == sqlTokWord && !isKeyword(p.cur().text) {
		alias = p.next().text
	}
	return FromItem{Table: name, Alias: alias, Lateral: lateral}, nil
}

// ---------------------------------------------------------
// INSERT parser
// ---------------------------------------------------------
func (p *SQLParser) parseInsert() (InsertStmt, error) {
	orWord := ""
	ignore := false
	if p.atWord("replace") {
		p.next()
		orWord = "REPLACE"
	} else {
		// INSERT [IGNORE] [OR IGNORE|REPLACE] INTO
		if p.acceptWord("ignore") {
			ignore = true
		}
		if p.acceptWord("or") {
			if p.acceptWord("replace") {
				orWord = "REPLACE"
			} else if p.acceptWord("ignore") {
				ignore = true
				orWord = "IGNORE"
			} else {
				return InsertStmt{}, p.errf(p.cur(), "unsupported INSERT OR %s", strings.ToUpper(p.cur().text))
			}
		}
	}
	if _, err := p.expectWord("into"); err != nil {
		return InsertStmt{}, err
	}
	tbl, err := p.ident()
	if err != nil {
		return InsertStmt{}, err
	}
	if p.acceptPunct(".") {
		tbl2, err := p.ident()
		if err != nil {
			return InsertStmt{}, err
		}
		tbl = tbl + "." + tbl2
	}

	var cols []string
	if p.acceptPunct("(") {
		for {
			c, err := p.ident()
			if err != nil {
				return InsertStmt{}, err
			}
			cols = append(cols, c)
			if p.acceptPunct(")") {
				break
			}
			if err := p.expectPunct(","); err != nil {
				return InsertStmt{}, err
			}
		}
	}

	var rows [][]Expr
	var sel SQLStmt
	if p.acceptWord("values") {
		for {
			if err := p.expectPunct("("); err != nil {
				return InsertStmt{}, err
			}
			var row []Expr
			for {
				e, err := p.parseExpr()
				if err != nil {
					return InsertStmt{}, err
				}
				row = append(row, e)
				if p.acceptPunct(")") {
					break
				}
				if err := p.expectPunct(","); err != nil {
					return InsertStmt{}, err
				}
			}
			rows = append(rows, row)
			if !p.acceptPunct(",") {
				break
			}
		}
	} else if p.acceptWord("select") || p.atPunct("(") {
		// INSERT ... SELECT
		s, err := p.parseStmtCore()
		if err != nil {
			return InsertStmt{}, err
		}
		sel = s
	} else {
		return InsertStmt{}, p.errf(p.cur(), "expected VALUES or SELECT in INSERT")
	}

	var returning []Expr
	if p.acceptWord("returning") {
		for {
			e, err := p.parseExpr()
			if err != nil {
				return InsertStmt{}, err
			}
			returning = append(returning, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	// Upsert tail: ON CONFLICT / ON DUPLICATE KEY UPDATE.
	var conflict *ConflictClause
	if p.acceptWord("on") {
		if p.acceptWord("conflict") {
			cc := &ConflictClause{Action: "DO NOTHING"}
			if p.acceptPunct("(") {
				for {
					c, err := p.ident()
					if err != nil {
						return InsertStmt{}, err
					}
					cc.Target = append(cc.Target, c)
					if p.acceptPunct(")") {
						break
					}
					if err := p.expectPunct(","); err != nil {
						return InsertStmt{}, err
					}
				}
			}
			if p.acceptWord("where") {
				cond, err := p.parseExpr()
				if err != nil {
					return InsertStmt{}, err
				}
				cc.Where = cond
			}
			if p.acceptWord("do") {
				if p.acceptWord("nothing") {
					cc.Action = "DO NOTHING"
				} else if p.acceptWord("update") {
					cc.Action = "DO UPDATE"
					if _, err := p.expectWord("set"); err != nil {
						return InsertStmt{}, err
					}
					sets, err := p.parseAssignList("where")
					if err != nil {
						return InsertStmt{}, err
					}
					cc.Assignments = sets
					if p.acceptWord("where") {
						cond, err := p.parseExpr()
						if err != nil {
							return InsertStmt{}, err
						}
						cc.Where = cond
					}
				} else {
					return InsertStmt{}, p.errf(p.cur(), "expected NOTHING or UPDATE after DO")
				}
			}
			conflict = cc
		} else if p.acceptWord("duplicate") {
			if _, err := p.expectWord("key"); err != nil {
				return InsertStmt{}, err
			}
			if _, err := p.expectWord("update"); err != nil {
				return InsertStmt{}, err
			}
			sets, err := p.parseAssignList("")
			if err != nil {
				return InsertStmt{}, err
			}
			conflict = &ConflictClause{Action: "DUPLICATE KEY", Assignments: sets, MySQL: true}
		} else {
			return InsertStmt{}, p.errf(p.cur(), "expected CONFLICT or DUPLICATE after ON")
		}
	}

	return InsertStmt{
		Table:      tbl,
		Columns:    cols,
		Rows:       rows,
		Select:     sel,
		Returning:  returning,
		Conflict:   conflict,
		Ignore:     ignore,
		OrReplace:  orWord == "REPLACE",
		OrConflict: orWord,
	}, nil
}

// ---------------------------------------------------------
// UPDATE parser
// ---------------------------------------------------------
// parseAssignList parses `col = expr, col = expr ...` stopping at stopWord
// (e.g. "where") or statement end.
func (p *SQLParser) parseAssignList(stopWord string) ([]AssignPair, error) {
	var sets []AssignPair
	for {
		c, err := p.ident()
		if err != nil {
			return nil, err
		}
		if err := p.expectPunct("="); err != nil {
			return nil, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return nil, err
		}
		sets = append(sets, AssignPair{Column: c, Value: val})
		if !p.acceptPunct(",") {
			break
		}
	}
	return sets, nil
}

func (p *SQLParser) parseUpdate() (UpdateStmt, error) {
	tbl, err := p.ident()
	if err != nil {
		return UpdateStmt{}, err
	}
	if p.acceptPunct(".") {
		tbl2, err := p.ident()
		if err != nil {
			return UpdateStmt{}, err
		}
		tbl = tbl + "." + tbl2
	}
	alias := ""
	if p.acceptWord("as") {
		a, err := p.ident()
		if err != nil {
			return UpdateStmt{}, err
		}
		alias = a
	} else if p.cur().kind == sqlTokWord && !isKeyword(p.cur().text) && !p.atWord("set") {
		alias = p.next().text
	}

	if _, err := p.expectWord("set"); err != nil {
		return UpdateStmt{}, err
	}

	sets, err := p.parseAssignList("where")
	if err != nil {
		return UpdateStmt{}, err
	}

	var where Expr
	if p.acceptWord("where") {
		e, err := p.parseExpr()
		if err != nil {
			return UpdateStmt{}, err
		}
		where = e
	}

	var from []FromItem
	if p.acceptWord("from") {
		for {
			item, err := p.parseFromItem()
			if err != nil {
				return UpdateStmt{}, err
			}
			from = append(from, item)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	var returning []Expr
	if p.acceptWord("returning") {
		for {
			e, err := p.parseExpr()
			if err != nil {
				return UpdateStmt{}, err
			}
			returning = append(returning, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	return UpdateStmt{
		Table:     tbl,
		Alias:     alias,
		Sets:      sets,
		From:      from,
		Where:     where,
		Returning: returning,
	}, nil
}

// ---------------------------------------------------------
// DELETE parser
// ---------------------------------------------------------
func (p *SQLParser) parseDelete() (DeleteStmt, error) {
	p.acceptWord("from") // optional DELETE FROM table
	tbl, err := p.ident()
	if err != nil {
		return DeleteStmt{}, err
	}
	if p.acceptPunct(".") {
		tbl2, err := p.ident()
		if err != nil {
			return DeleteStmt{}, err
		}
		tbl = tbl + "." + tbl2
	}
	alias := ""
	if p.acceptWord("as") {
		a, err := p.ident()
		if err != nil {
			return DeleteStmt{}, err
		}
		alias = a
	} else if p.cur().kind == sqlTokWord && !isKeyword(p.cur().text) && !p.atWord("where") {
		alias = p.next().text
	}

	var where Expr
	if p.acceptWord("where") {
		e, err := p.parseExpr()
		if err != nil {
			return DeleteStmt{}, err
		}
		where = e
	}

	var returning []Expr
	if p.acceptWord("returning") {
		for {
			e, err := p.parseExpr()
			if err != nil {
				return DeleteStmt{}, err
			}
			returning = append(returning, e)
			if !p.acceptPunct(",") {
				break
			}
		}
	}

	return DeleteStmt{
		Table:     tbl,
		Alias:     alias,
		Where:     where,
		Returning: returning,
	}, nil
}

// ---------------------------------------------------------
// VALUES parser
// ---------------------------------------------------------
func (p *SQLParser) parseValues() (ValuesStmt, error) {
	var rows [][]Expr
	for {
		if err := p.expectPunct("("); err != nil {
			return ValuesStmt{}, err
		}
		var row []Expr
		for {
			e, err := p.parseExpr()
			if err != nil {
				return ValuesStmt{}, err
			}
			row = append(row, e)
			if p.acceptPunct(")") {
				break
			}
			if err := p.expectPunct(","); err != nil {
				return ValuesStmt{}, err
			}
		}
		rows = append(rows, row)
		if !p.acceptPunct(",") {
			break
		}
	}
	return ValuesStmt{Rows: rows}, nil
}

// ---------------------------------------------------------
// Expression parser (Pratt parser style)
// ---------------------------------------------------------
func (p *SQLParser) parseExpr() (Expr, error) {
	return p.parseOrExpr()
}

func (p *SQLParser) parseOrExpr() (Expr, error) {
	left, err := p.parseAndExpr()
	if err != nil {
		return nil, err
	}
	for p.acceptWord("or") {
		right, err := p.parseAndExpr()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: "OR", Left: left, Right: right}
	}
	return left, nil
}

func (p *SQLParser) parseAndExpr() (Expr, error) {
	left, err := p.parseNotExpr()
	if err != nil {
		return nil, err
	}
	for p.acceptWord("and") {
		right, err := p.parseNotExpr()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: "AND", Left: left, Right: right}
	}
	return left, nil
}

func (p *SQLParser) parseNotExpr() (Expr, error) {
	if p.acceptWord("not") {
		sub, err := p.parseNotExpr()
		if err != nil {
			return nil, err
		}
		return UnaryExpr{Op: "NOT", Operand: sub}, nil
	}
	return p.parseCompExpr()
}

func (p *SQLParser) parseCompExpr() (Expr, error) {
	left, err := p.parseAdditiveExpr()
	if err != nil {
		return nil, err
	}

	t := p.cur()
	if t.kind == sqlTokWord || t.kind == sqlTokPunct {
		op := strings.ToUpper(t.text)
		if op == "=" || op == "<" || op == ">" || op == "<=" || op == ">=" || op == "!=" || op == "<>" || op == "LIKE" || op == "ILIKE" {
			p.next()
			right, err := p.parseAdditiveExpr()
			if err != nil {
				return nil, err
			}
			return BinaryExpr{Op: op, Left: left, Right: right}, nil
		}
		if op == "IS" {
			p.next()
			neg := p.acceptWord("not")
			what, err := p.ident()
			if err != nil {
				return nil, err
			}
			return IsExpr{Left: left, Negated: neg, What: strings.ToUpper(what)}, nil
		}
		if op == "IN" || op == "NOT" {
			neg := op == "NOT"
			if neg {
				p.next()
				if !p.acceptWord("in") {
					return nil, p.errf(p.cur(), "expected IN after NOT")
				}
			} else {
				p.next()
			}
			if p.acceptPunct("(") {
				if p.acceptWord("select") || p.atWord("with") {
					// subquery
					// back up slightly or parse stmt core
					p.pos-- // step back
					s, err := p.parseStmt()
					if err != nil {
						return nil, err
					}
					if err := p.expectPunct(")"); err != nil {
						return nil, err
					}
					return InExpr{Left: left, Subquery: s, Negated: neg}, nil
				}
				var list []Expr
				for {
					e, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					list = append(list, e)
					if p.acceptPunct(")") {
						break
					}
					if err := p.expectPunct(","); err != nil {
						return nil, err
					}
				}
				return InExpr{Left: left, Right: list, Negated: neg}, nil
			}
		}
	}
	return left, nil
}

func (p *SQLParser) parseAdditiveExpr() (Expr, error) {
	left, err := p.parseMultiplicativeExpr()
	if err != nil {
		return nil, err
	}
	for p.atPunct("+") || p.atPunct("-") || p.atWord("||") {
		op := p.next().text
		right, err := p.parseMultiplicativeExpr()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *SQLParser) parseMultiplicativeExpr() (Expr, error) {
	left, err := p.parseUnaryExpr()
	if err != nil {
		return nil, err
	}
	for p.atPunct("*") || p.atPunct("/") || p.atPunct("%") {
		op := p.next().text
		right, err := p.parseUnaryExpr()
		if err != nil {
			return nil, err
		}
		left = BinaryExpr{Op: op, Left: left, Right: right}
	}
	return left, nil
}

func (p *SQLParser) parseUnaryExpr() (Expr, error) {
	if p.atPunct("-") || p.atPunct("+") {
		op := p.next().text
		operand, err := p.parseUnaryExpr()
		if err != nil {
			return nil, err
		}
		return UnaryExpr{Op: op, Operand: operand}, nil
	}
	return p.parsePostfixExpr()
}

func (p *SQLParser) parsePostfixExpr() (Expr, error) {
	expr, err := p.parsePrimaryExpr()
	if err != nil {
		return nil, err
	}
	for {
		if p.acceptPunct(".") {
			// column access or qualifier
			col, err := p.ident()
			if err != nil {
				return nil, err
			}
			if le, ok := expr.(ColumnExpr); ok {
				expr = ColumnExpr{Table: le.Name, Name: col}
			} else if le, ok := expr.(LiteralExpr); ok && le.Kind == "identifier" {
				expr = ColumnExpr{Table: le.Text, Name: col}
			} else {
				return nil, p.errf(p.cur(), "invalid qualification")
			}
		} else if p.acceptPunct("[") {
			// array index e.g. [1]
			idx, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct("]"); err != nil {
				return nil, err
			}
			expr = FuncExpr{Name: "INDEX", Args: []Expr{expr, idx}}
		} else if p.acceptWord("::") || p.atPunct("::") {
			p.acceptWord("::")
			p.acceptPunct("::")
			typ, err := p.ident()
			if err != nil {
				return nil, err
			}
			expr = CastExpr{Type: typ, Val: expr, Postgres: true}
		} else {
			break
		}
	}
	return expr, nil
}

func (p *SQLParser) parsePrimaryExpr() (Expr, error) {
	t := p.cur()
	switch t.kind {
	case sqlTokParam:
		p.next()
		return ParamExpr{Index: 1, Style: t.text}, nil
	case sqlTokNumber:
		p.next()
		return LiteralExpr{Kind: "number", Text: t.text}, nil
	case sqlTokString:
		p.next()
		return LiteralExpr{Kind: "string", Text: t.text}, nil
	case sqlTokWord, sqlTokIdent:
		name := t.text
		p.next()
		if strings.EqualFold(name, "null") {
			return LiteralExpr{Kind: "null", Text: "null"}, nil
		}
		if strings.EqualFold(name, "true") || strings.EqualFold(name, "false") {
			return LiteralExpr{Kind: "bool", Text: strings.ToLower(name)}, nil
		}
		// EXTRACT(field FROM expr)
		if strings.EqualFold(name, "extract") && p.acceptPunct("(") {
			field, err := p.ident()
			if err != nil {
				return nil, err
			}
			if _, err := p.expectWord("from"); err != nil {
				return nil, err
			}
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return ExtractExpr{Field: strings.ToUpper(field), Val: val}, nil
		}
		// CAST(expr AS type)
		if strings.EqualFold(name, "cast") && p.acceptPunct("(") {
			val, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if _, err := p.expectWord("as"); err != nil {
				return nil, err
			}
			typ, err := p.captureTypeText()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return CastExpr{Type: typ, Val: val}, nil
		}
		// check if function call
		if p.acceptPunct("(") {
			distinct := p.acceptWord("distinct")
			var args []Expr
			star := false
			if p.acceptPunct("*") {
				star = true
			} else if !p.acceptPunct(")") {
				for {
					arg, err := p.parseExpr()
					if err != nil {
						return nil, err
					}
					args = append(args, arg)
					if p.acceptPunct(")") {
						break
					}
					if err := p.expectPunct(","); err != nil {
						return nil, err
					}
				}
			}
			// check filter clause if any (e.g. COUNT(*) FILTER (WHERE ...))
			if p.acceptWord("filter") {
				if err := p.expectPunct("("); err != nil {
					return nil, err
				}
				if _, err := p.expectWord("where"); err != nil {
					return nil, err
				}
				cond, err := p.parseExpr()
				if err != nil {
					return nil, err
				}
				if err := p.expectPunct(")"); err != nil {
					return nil, err
				}
				args = append(args, cond) // attach filter condition as last arg for now
			}
			return FuncExpr{Name: name, Args: args, Distinct: distinct, Star: star}, nil
		}
		return LiteralExpr{Kind: "identifier", Text: name}, nil
	case sqlTokPunct:
		if t.text == "(" {
			p.next()
			// could be subquery or grouped expr
			if p.acceptWord("select") || p.atWord("with") {
				p.pos--
				s, err := p.parseStmt()
				if err != nil {
					return nil, err
				}
				if err := p.expectPunct(")"); err != nil {
					return nil, err
				}
				return SubqueryExpr{Query: s}, nil
			}
			e, err := p.parseExpr()
			if err != nil {
				return nil, err
			}
			if err := p.expectPunct(")"); err != nil {
				return nil, err
			}
			return e, nil
		}
	}
	return nil, p.errf(t, "unexpected expression token %s", t.describe())
}

func isKeyword(w string) bool {
	switch strings.ToLower(w) {
	case "from", "where", "group", "having", "order", "limit", "offset", "for", "as", "left", "right", "inner", "full", "cross", "join", "on", "using", "union", "intersect", "except", "returning":
		return true
	}
	return false
}

// captureTypeText captures a type name (optionally multi-word, e.g. double
// precision) after CAST(... AS. Stops at the matching close paren.
func (p *SQLParser) captureTypeText() (string, error) {
	var parts []string
	for {
		t := p.cur()
		if t.kind == sqlTokEOF {
			return "", p.errf(t, "unterminated CAST type")
		}
		if p.atPunct(")") {
			break
		}
		if t.kind == sqlTokWord || t.kind == sqlTokIdent {
			parts = append(parts, t.text)
			p.next()
			continue
		}
		if p.atPunct("(") {
			// type modifiers: numeric(12,2)
			depth := 0
			for {
				tt := p.cur()
				if tt.kind == sqlTokEOF {
					return "", p.errf(tt, "unbalanced parentheses in CAST type")
				}
				if p.atPunct("(") {
					depth++
				}
				if p.atPunct(")") {
					depth--
				}
				parts = append(parts, tt.text)
				p.next()
				if depth == 0 {
					break
				}
			}
			continue
		}
		parts = append(parts, t.text)
		p.next()
	}
	if len(parts) == 0 {
		return "", p.errf(p.cur(), "missing type in CAST")
	}
	return strings.Join(parts, " "), nil
}
