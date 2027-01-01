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

	return InsertStmt{
		Table:     tbl,
		Columns:   cols,
		Rows:      rows,
		Select:    sel,
		Returning: returning,
	}, nil
}

// ---------------------------------------------------------
// UPDATE parser
// ---------------------------------------------------------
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

	var sets []AssignPair
	for {
		c, err := p.ident()
		if err != nil {
			return UpdateStmt{}, err
		}
		if err := p.expectPunct("="); err != nil {
			return UpdateStmt{}, err
		}
		val, err := p.parseExpr()
		if err != nil {
			return UpdateStmt{}, err
		}
		sets = append(sets, AssignPair{Column: c, Value: val})
		if !p.acceptPunct(",") {
			break
		}
	}

	var where Expr
	if p.acceptWord("where") {
		e, err := p.parseExpr()
		if err != nil {
			return UpdateStmt{}, err
		}
		where = e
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
		left = binaryExpr{Op: "OR", Left: left, Right: right}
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
		left = binaryExpr{Op: "AND", Left: left, Right: right}
	}
	return left, nil
}

func (p *SQLParser) parseNotExpr() (Expr, error) {
	if p.acceptWord("not") {
		sub, err := p.parseNotExpr()
		if err != nil {
			return nil, err
		}
		return unaryExpr{Op: "NOT", Operand: sub}, nil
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
			return binaryExpr{Op: op, Left: left, Right: right}, nil
		}
		if op == "IS" {
			p.next()
			neg := p.acceptWord("not")
			what, err := p.ident()
			if err != nil {
				return nil, err
			}
			return isExpr{Left: left, Negated: neg, What: strings.ToUpper(what)}, nil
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
					return inExpr{Left: left, Subquery: s, Negated: neg}, nil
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
				return inExpr{Left: left, Right: list, Negated: neg}, nil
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
		left = binaryExpr{Op: op, Left: left, Right: right}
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
		left = binaryExpr{Op: op, Left: left, Right: right}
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
		return unaryExpr{Op: op, Operand: operand}, nil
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
			if le, ok := expr.(columnExpr); ok {
				expr = columnExpr{Table: le.Name, Name: col}
			} else if le, ok := expr.(literalExpr); ok && le.Kind == "identifier" {
				expr = columnExpr{Table: le.Text, Name: col}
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
			expr = funcExpr{Name: "INDEX", Args: []Expr{expr, idx}}
		} else if p.acceptWord("::") || p.atPunct("::") {
			p.acceptWord("::")
			p.acceptPunct("::")
			typ, err := p.ident()
			if err != nil {
				return nil, err
			}
			expr = castExpr{Type: typ, Val: expr, Postgres: true}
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
		return paramExpr{Index: 1, Style: t.text}, nil
	case sqlTokNumber:
		p.next()
		return literalExpr{Kind: "number", Text: t.text}, nil
	case sqlTokString:
		p.next()
		return literalExpr{Kind: "string", Text: t.text}, nil
	case sqlTokWord, sqlTokIdent:
		name := t.text
		p.next()
		if strings.EqualFold(name, "null") {
			return literalExpr{Kind: "null", Text: "null"}, nil
		}
		if strings.EqualFold(name, "true") || strings.EqualFold(name, "false") {
			return literalExpr{Kind: "bool", Text: strings.ToLower(name)}, nil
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
			return funcExpr{Name: name, Args: args, Distinct: distinct, Star: star}, nil
		}
		return literalExpr{Kind: "identifier", Text: name}, nil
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
				return subqueryExpr{Query: s}, nil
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
