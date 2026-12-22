package codegen

import (
	"fmt"
	"strings"
)

// ddlConstraintStarters are the words that end a column type / default
// expression and begin a column constraint.
var ddlConstraintStarters = map[string]bool{
	"not":        true,
	"null":       true,
	"default":    true,
	"primary":    true,
	"unique":     true,
	"references": true,
	"check":      true,
	"generated":  true,
	"constraint": true,
	"collate":    true,
}

const pgDefaultNamespace = "public"

// ParseDDL parses the documented DDL subset (docs/codegen.md §DDL subset) into
// a Schema. Errors carry 1-based line:column positions. Anything outside the
// subset fails closed; nothing is silently ignored.
func ParseDDL(src []byte, dialect string) (Schema, error) {
	if dialect != "postgresql" {
		return Schema{}, fmt.Errorf("DDL parsing for dialect %q is not implemented (planned for 0.3.5)", dialect)
	}
	toks, err := lexDDL(src)
	if err != nil {
		return Schema{}, err
	}
	p := &ddlParser{
		src:       src,
		toks:      toks,
		dialect:   dialect,
		defaultNS: pgDefaultNamespace,
		schema:    Schema{Dialect: dialect},
		nsIndex:   map[string]int{},
	}
	if err := p.parse(); err != nil {
		return Schema{}, err
	}
	if len(p.schema.Names) == 0 {
		return Schema{}, fmt.Errorf("no CREATE TABLE statements found")
	}
	if err := p.schema.Validate(); err != nil {
		return Schema{}, err
	}
	return p.schema, nil
}

// MergeSchemas appends the tables of add to base, preserving source order and
// rejecting duplicate namespaces/tables. It is used to apply several -ddl
// files in flag order.
func MergeSchemas(base, add Schema) (Schema, error) {
	if base.Dialect == "" {
		base.Dialect = add.Dialect
	}
	if add.Dialect != "" && add.Dialect != base.Dialect {
		return Schema{}, fmt.Errorf("cannot merge schema for dialect %q into %q", add.Dialect, base.Dialect)
	}
	out := base
	out.Names = append([]Namespace(nil), base.Names...)
	idx := make(map[string]int, len(out.Names))
	for i, ns := range out.Names {
		idx[ns.Name] = i
	}
	for _, addNS := range add.Names {
		if i, ok := idx[addNS.Name]; ok {
			have := make(map[string]bool, len(out.Names[i].Tables))
			for _, t := range out.Names[i].Tables {
				have[t.Name] = true
			}
			for _, t := range addNS.Tables {
				if have[t.Name] {
					return Schema{}, fmt.Errorf("duplicate table %q in namespace %q", t.Name, addNS.Name)
				}
				out.Names[i].Tables = append(out.Names[i].Tables, t)
			}
			continue
		}
		idx[addNS.Name] = len(out.Names)
		out.Names = append(out.Names, Namespace{Name: addNS.Name, Tables: append([]Table(nil), addNS.Tables...)})
	}
	return out, nil
}

type ddlParser struct {
	src       []byte
	toks      []ddlToken
	pos       int
	dialect   string
	defaultNS string
	schema    Schema
	nsIndex   map[string]int
}

func (p *ddlParser) cur() ddlToken { return p.toks[p.pos] }

func (p *ddlParser) next() ddlToken {
	t := p.toks[p.pos]
	if t.kind != ddlTokEOF {
		p.pos++
	}
	return t
}

func (p *ddlParser) atWord(w string) bool {
	t := p.cur()
	return t.kind == ddlTokWord && strings.EqualFold(t.text, w)
}

func (p *ddlParser) atPunct(s string) bool {
	t := p.cur()
	return t.kind == ddlTokPunct && t.text == s
}

func (p *ddlParser) acceptWord(w string) bool {
	if p.atWord(w) {
		p.pos++
		return true
	}
	return false
}

func (p *ddlParser) acceptPunct(s string) bool {
	if p.atPunct(s) {
		p.pos++
		return true
	}
	return false
}

func (p *ddlParser) expectWord(w string) (ddlToken, error) {
	t := p.cur()
	if t.kind == ddlTokWord && strings.EqualFold(t.text, w) {
		p.pos++
		return t, nil
	}
	return t, p.errf(t, "expected %q, got %s", w, t.describe())
}

func (p *ddlParser) expectPunct(s string) error {
	t := p.cur()
	if !p.atPunct(s) {
		return p.errf(t, "expected %q, got %s", s, t.describe())
	}
	p.pos++
	return nil
}

func (p *ddlParser) errf(t ddlToken, format string, args ...any) error {
	return fmt.Errorf("%d:%d: %s", t.line, t.col, fmt.Sprintf(format, args...))
}

func (p *ddlParser) atStatementEnd() bool {
	return p.cur().kind == ddlTokEOF || p.atPunct(";")
}

func (p *ddlParser) skipSemicolons() {
	for p.acceptPunct(";") {
	}
}

func (p *ddlParser) expectStatementEnd() error {
	if p.cur().kind == ddlTokEOF {
		return nil
	}
	if p.acceptPunct(";") {
		return nil
	}
	return p.errf(p.cur(), "expected ';' or end of input, got %s", p.cur().describe())
}

func (p *ddlParser) skipStatement() error {
	for {
		t := p.cur()
		if t.kind == ddlTokEOF || p.atPunct(";") {
			return nil
		}
		p.pos++
	}
}

func (p *ddlParser) parse() error {
	for {
		p.skipSemicolons()
		if p.cur().kind == ddlTokEOF {
			return nil
		}
		var err error
		switch {
		case p.atWord("create"):
			err = p.parseCreate()
		case p.atWord("alter"):
			err = p.parseAlter()
		case p.atWord("drop"):
			err = p.parseDrop()
		case p.atWord("comment") || p.atWord("grant") || p.atWord("revoke") || p.atWord("set") || p.atWord("use"):
			err = p.skipStatement()
		default:
			return p.errf(p.cur(), "unsupported DDL statement %s", p.cur().describe())
		}
		if err != nil {
			return err
		}
		if err := p.expectStatementEnd(); err != nil {
			return err
		}
	}
}

func (p *ddlParser) parseCreate() error {
	p.next() // CREATE
	if p.acceptWord("or") {
		if _, err := p.expectWord("replace"); err != nil {
			return err
		}
	}
	switch {
	case p.acceptWord("table"):
		return p.parseCreateTable()
	case p.acceptWord("schema"):
		return p.parseCreateSchema()
	case p.acceptWord("index"), p.acceptWord("extension"), p.acceptWord("sequence"):
		return p.skipStatement()
	case p.acceptWord("unique"):
		if _, err := p.expectWord("index"); err != nil {
			return err
		}
		return p.skipStatement()
	case p.atWord("type"), p.atWord("view"), p.atWord("materialized"), p.atWord("function"),
		p.atWord("procedure"), p.atWord("trigger"), p.atWord("domain"), p.atWord("policy"),
		p.atWord("rule"), p.atWord("temporary"), p.atWord("temp"), p.atWord("unlogged"):
		return p.errf(p.cur(), "unsupported DDL statement CREATE %s", strings.ToUpper(p.cur().text))
	default:
		return p.errf(p.cur(), "unsupported DDL statement CREATE %s", p.cur().describe())
	}
}

func (p *ddlParser) parseCreateSchema() error {
	if p.acceptWord("if") {
		if _, err := p.expectWord("not"); err != nil {
			return err
		}
		if _, err := p.expectWord("exists"); err != nil {
			return err
		}
	}
	if _, err := p.ident(); err != nil {
		return err
	}
	// A schema without tables emits no code; namespace state is created on
	// demand by CREATE TABLE.
	return nil
}

func (p *ddlParser) parseCreateTable() error {
	if p.acceptWord("if") {
		if _, err := p.expectWord("not"); err != nil {
			return err
		}
		if _, err := p.expectWord("exists"); err != nil {
			return err
		}
	}
	ns, name, nameTok, err := p.qualifiedName()
	if err != nil {
		return err
	}
	if p.atWord("as") {
		return p.errf(p.cur(), "CREATE TABLE ... AS is not supported")
	}
	if p.atWord("of") || p.atWord("partition") {
		return p.errf(p.cur(), "CREATE TABLE %s is not supported", strings.ToUpper(p.cur().text))
	}
	if err := p.expectPunct("("); err != nil {
		return err
	}
	t := Table{Name: name}
	for {
		if p.acceptPunct(")") {
			break
		}
		if p.cur().kind == ddlTokEOF {
			return p.errf(p.cur(), "unexpected end of input in CREATE TABLE %q", name)
		}
		if p.isTableConstraintStart() {
			if err := p.parseTableConstraint(&t); err != nil {
				return err
			}
		} else if err := p.parseColumn(&t); err != nil {
			return err
		}
		if p.acceptPunct(",") {
			continue
		}
		if p.acceptPunct(")") {
			break
		}
		return p.errf(p.cur(), "expected ',' or ')' after table element, got %s", p.cur().describe())
	}
	if len(t.Columns) == 0 {
		return p.errf(nameTok, "table %q has no columns", name)
	}
	if !p.atStatementEnd() {
		return p.errf(p.cur(), "unsupported table option %s", p.cur().describe())
	}
	// SQL semantics: PRIMARY KEY and identity columns are NOT NULL.
	pk := make(map[string]bool, len(t.PrimaryKey))
	for _, c := range t.PrimaryKey {
		pk[c] = true
	}
	for i := range t.Columns {
		if pk[t.Columns[i].Name] || t.Columns[i].Identity {
			t.Columns[i].Nullable = false
		}
	}
	return p.addTable(ns, t, nameTok)
}

func (p *ddlParser) isTableConstraintStart() bool {
	switch strings.ToLower(p.cur().text) {
	case "constraint", "primary", "unique", "foreign", "check", "exclude":
		return p.cur().kind == ddlTokWord
	}
	return false
}

func (p *ddlParser) addTable(ns string, t Table, at ddlToken) error {
	i, ok := p.nsIndex[ns]
	if !ok {
		i = len(p.schema.Names)
		p.nsIndex[ns] = i
		p.schema.Names = append(p.schema.Names, Namespace{Name: ns})
	}
	for _, have := range p.schema.Names[i].Tables {
		if have.Name == t.Name {
			return p.errf(at, "duplicate table %q in namespace %q", t.Name, ns)
		}
	}
	p.schema.Names[i].Tables = append(p.schema.Names[i].Tables, t)
	return nil
}

func (p *ddlParser) parseColumn(t *Table) error {
	nameTok := p.cur()
	name, err := p.ident()
	if err != nil {
		return err
	}
	sqlType, err := p.captureType(fmt.Sprintf("column %q", name))
	if err != nil {
		return err
	}
	col := Column{Name: name, SQLType: sqlType, Nullable: true}
loop:
	for {
		switch {
		case p.acceptWord("constraint"):
			if _, err := p.ident(); err != nil {
				return err
			}
		case p.acceptWord("not"):
			if _, err := p.expectWord("null"); err != nil {
				return err
			}
			col.Nullable = false
		case p.acceptWord("null"):
			col.Nullable = true
		case p.acceptWord("default"):
			def, err := p.captureExpr()
			if err != nil {
				return err
			}
			col.Default = def
		case p.acceptWord("primary"):
			if _, err := p.expectWord("key"); err != nil {
				return err
			}
			if len(t.PrimaryKey) > 0 {
				return p.errf(nameTok, "duplicate primary key in table %q", t.Name)
			}
			t.PrimaryKey = []string{name}
		case p.acceptWord("unique"):
			t.Unique = append(t.Unique, []string{name})
		case p.acceptWord("references"):
			fk, err := p.parseReferences(ForeignKey{Columns: []string{name}})
			if err != nil {
				return err
			}
			t.ForeignKeys = append(t.ForeignKeys, fk)
		case p.acceptWord("check"):
			if err := p.skipBalancedParens(); err != nil {
				return err
			}
		case p.acceptWord("generated"):
			if err := p.parseGenerated(&col); err != nil {
				return err
			}
		case p.acceptWord("collate"):
			if _, err := p.ident(); err != nil {
				return err
			}
		default:
			break loop
		}
	}
	t.Columns = append(t.Columns, col)
	return nil
}

func (p *ddlParser) parseGenerated(col *Column) error {
	if !p.acceptWord("always") {
		if _, err := p.expectWord("by"); err != nil {
			return err
		}
		if _, err := p.expectWord("default"); err != nil {
			return err
		}
	}
	if _, err := p.expectWord("as"); err != nil {
		return err
	}
	if !p.acceptWord("identity") {
		return p.errf(p.cur(), "generated columns are not supported (only GENERATED ... AS IDENTITY)")
	}
	col.Identity = true
	if p.atPunct("(") {
		return p.skipBalancedParens()
	}
	return nil
}

func (p *ddlParser) parseTableConstraint(t *Table) error {
	if p.acceptWord("constraint") {
		if _, err := p.ident(); err != nil {
			return err
		}
	}
	switch {
	case p.acceptWord("primary"):
		if _, err := p.expectWord("key"); err != nil {
			return err
		}
		cols, err := p.parseColumnList()
		if err != nil {
			return err
		}
		if len(t.PrimaryKey) > 0 {
			return p.errf(p.cur(), "duplicate primary key in table %q", t.Name)
		}
		t.PrimaryKey = cols
	case p.acceptWord("unique"):
		cols, err := p.parseColumnList()
		if err != nil {
			return err
		}
		t.Unique = append(t.Unique, cols)
	case p.acceptWord("foreign"):
		if _, err := p.expectWord("key"); err != nil {
			return err
		}
		cols, err := p.parseColumnList()
		if err != nil {
			return err
		}
		if _, err := p.expectWord("references"); err != nil {
			return err
		}
		fk, err := p.parseReferences(ForeignKey{Columns: cols})
		if err != nil {
			return err
		}
		t.ForeignKeys = append(t.ForeignKeys, fk)
	case p.acceptWord("check"):
		return p.skipBalancedParens()
	case p.atWord("exclude"):
		return p.errf(p.cur(), "EXCLUDE constraints are not supported")
	default:
		return p.errf(p.cur(), "unsupported table constraint %s", p.cur().describe())
	}
	return nil
}

func (p *ddlParser) parseReferences(fk ForeignKey) (ForeignKey, error) {
	_, table, _, err := p.qualifiedName()
	if err != nil {
		return fk, err
	}
	fk.RefTable = table
	if p.atPunct("(") {
		cols, err := p.parseColumnList()
		if err != nil {
			return fk, err
		}
		fk.RefColumns = cols
	}
	for {
		if p.acceptWord("on") {
			action := p.cur()
			switch {
			case p.acceptWord("delete"):
				text, err := p.parseRefAction()
				if err != nil {
					return fk, err
				}
				fk.OnDelete = text
			case p.acceptWord("update"):
				if _, err := p.parseRefAction(); err != nil {
					return fk, err
				}
			default:
				return fk, p.errf(action, "expected DELETE or UPDATE after ON")
			}
			continue
		}
		if p.acceptWord("match") {
			if _, err := p.ident(); err != nil {
				return fk, err
			}
			continue
		}
		break
	}
	return fk, nil
}

func (p *ddlParser) parseRefAction() (string, error) {
	switch {
	case p.acceptWord("cascade"):
		return "cascade", nil
	case p.acceptWord("restrict"):
		return "restrict", nil
	case p.acceptWord("no"):
		if _, err := p.expectWord("action"); err != nil {
			return "", err
		}
		return "no action", nil
	case p.acceptWord("set"):
		switch {
		case p.acceptWord("null"):
			return "set null", nil
		case p.acceptWord("default"):
			return "set default", nil
		}
		return "", p.errf(p.cur(), "expected NULL or DEFAULT after SET")
	default:
		return "", p.errf(p.cur(), "unsupported referential action %s", p.cur().describe())
	}
}

func (p *ddlParser) parseColumnList() ([]string, error) {
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	var cols []string
	for {
		name, err := p.ident()
		if err != nil {
			return nil, err
		}
		cols = append(cols, name)
		if p.acceptPunct(",") {
			continue
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return cols, nil
	}
}

// captureType returns the verbatim type text (collapsed whitespace) up to the
// first top-level constraint starter, comma or closing paren.
func (p *ddlParser) captureType(context string) (string, error) {
	start := p.pos
	depth := 0
	last := -1
	for {
		t := p.cur()
		if t.kind == ddlTokEOF {
			break
		}
		if depth == 0 {
			if t.kind == ddlTokPunct && (t.text == "," || t.text == ")") {
				break
			}
			if t.kind == ddlTokWord && ddlConstraintStarters[strings.ToLower(t.text)] {
				break
			}
		}
		if t.kind == ddlTokPunct {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		last = p.pos
		p.pos++
	}
	if last < start {
		return "", p.errf(p.cur(), "missing type in %s", context)
	}
	raw := string(p.src[p.toks[start].start:p.toks[last].end])
	return collapseSpace(raw), nil
}

// captureExpr returns a DEFAULT expression's source text up to the next
// top-level constraint starter, comma or closing paren.
func (p *ddlParser) captureExpr() (string, error) {
	start := p.pos
	depth := 0
	last := -1
	for {
		t := p.cur()
		if t.kind == ddlTokEOF {
			break
		}
		if depth == 0 {
			if t.kind == ddlTokPunct && (t.text == "," || t.text == ")") {
				break
			}
			if t.kind == ddlTokWord && ddlConstraintStarters[strings.ToLower(t.text)] {
				// DEFAULT NULL is legal: let the first token through.
				if last >= start || !strings.EqualFold(t.text, "null") {
					break
				}
			}
		}
		if t.kind == ddlTokPunct {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		last = p.pos
		p.pos++
	}
	if last < start {
		return "", p.errf(p.cur(), "missing DEFAULT expression")
	}
	raw := string(p.src[p.toks[start].start:p.toks[last].end])
	return collapseSpace(raw), nil
}

func (p *ddlParser) skipBalancedParens() error {
	if err := p.expectPunct("("); err != nil {
		return err
	}
	depth := 1
	for depth > 0 {
		t := p.cur()
		if t.kind == ddlTokEOF {
			return p.errf(t, "unbalanced parentheses")
		}
		if t.kind == ddlTokPunct {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		p.pos++
	}
	return nil
}

func (p *ddlParser) ident() (string, error) {
	t := p.cur()
	switch t.kind {
	case ddlTokWord:
		p.pos++
		return p.fold(t.text), nil
	case ddlTokIdent:
		p.pos++
		return t.text, nil
	default:
		return "", p.errf(t, "expected identifier, got %s", t.describe())
	}
}

// fold applies the dialect's unquoted-identifier folding. Only PostgreSQL is
// accepted by ParseDDL today; the others keep their rules for the later slice.
func (p *ddlParser) fold(s string) string {
	switch p.dialect {
	case "postgresql":
		return strings.ToLower(s)
	case "oracle12", "oracle11":
		return strings.ToUpper(s)
	}
	return s
}

func (p *ddlParser) qualifiedName() (namespace, name string, at ddlToken, err error) {
	at = p.cur()
	first, err := p.ident()
	if err != nil {
		return "", "", at, err
	}
	if p.acceptPunct(".") {
		second, err := p.ident()
		if err != nil {
			return "", "", at, err
		}
		return first, second, at, nil
	}
	return p.defaultNS, first, at, nil
}

func (p *ddlParser) parseAlter() error {
	p.next() // ALTER
	if !p.acceptWord("table") {
		return p.errf(p.cur(), "only ALTER TABLE is supported, got ALTER %s", p.cur().describe())
	}
	ns, table, at, err := p.qualifiedName()
	if err != nil {
		return err
	}
	if !p.acceptWord("add") {
		return p.errf(p.cur(), "unsupported ALTER TABLE %s (only ADD COLUMN is supported)", p.cur().describe())
	}
	p.acceptWord("column")
	nsIdx, ok := p.nsIndex[ns]
	if !ok {
		return p.errf(at, "ALTER TABLE %q: unknown table", table)
	}
	tIdx := -1
	for i, t := range p.schema.Names[nsIdx].Tables {
		if t.Name == table {
			tIdx = i
			break
		}
	}
	if tIdx < 0 {
		return p.errf(at, "ALTER TABLE %q: unknown table", table)
	}
	return p.parseColumn(&p.schema.Names[nsIdx].Tables[tIdx])
}

func (p *ddlParser) parseDrop() error {
	p.next() // DROP
	if !p.acceptWord("table") {
		return p.errf(p.cur(), "unsupported DDL statement DROP %s (only DROP TABLE is ignored)", strings.ToUpper(p.cur().text))
	}
	if p.acceptWord("if") {
		if _, err := p.expectWord("exists"); err != nil {
			return err
		}
	}
	for {
		if _, _, _, err := p.qualifiedName(); err != nil {
			return err
		}
		if p.acceptPunct(",") {
			continue
		}
		break
	}
	if !p.acceptWord("cascade") {
		p.acceptWord("restrict")
	}
	return nil
}
