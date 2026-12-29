package schema

import (
	"fmt"
	"strings"
)

// ddlConstraintStarters end a column type / default expression and begin a
// column constraint. Dialect-specific additions are merged per dialect.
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

func constraintStarters(dialect string) map[string]bool {
	switch dialect {
	case "mysql":
		return func() map[string]bool {
			m := cloneSet(ddlConstraintStarters)
			m["auto_increment"] = true
			m["on"] = true // ON UPDATE CURRENT_TIMESTAMP
			m["key"] = true
			return m
		}()
	case "sqlite":
		m := cloneSet(ddlConstraintStarters)
		m["autoincrement"] = true
		return m
	}
	return ddlConstraintStarters
}

func cloneSet(in map[string]bool) map[string]bool {
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// defaultNamespace returns the namespace for unqualified names, or "" when the
// dialect requires an explicit namespace (offline DDL cannot know a MySQL
// database or an Oracle schema).
func defaultNamespace(dialect string) string {
	switch dialect {
	case "postgresql":
		return "public"
	case "sqlite":
		return "main"
	}
	return ""
}

// ParseDDL parses the documented DDL subset (docs/codegen.md §DDL subset) into
// a Schema. Errors carry 1-based line:column positions. Anything outside the
// subset fails closed; nothing is silently ignored.
//
// Unqualified table names use the dialect's default namespace (public for
// PostgreSQL, main for SQLite). MySQL and Oracle require qualified names
// (app.users / APP.USERS), or a preceding USE for MySQL, because an offline
// script cannot know the connected database/schema.
func ParseDDL(src []byte, dialect string) (Schema, error) {
	switch dialect {
	case "postgresql", "mysql", "sqlite", "oracle12", "oracle11":
	default:
		return Schema{}, fmt.Errorf("unknown dialect %q", dialect)
	}
	toks, err := lexDDL(src)
	if err != nil {
		return Schema{}, err
	}
	p := &ddlParser{
		src:        src,
		toks:       toks,
		dialect:    dialect,
		defaultNS:  defaultNamespace(dialect),
		starters:   constraintStarters(dialect),
		schema:     Schema{Dialect: dialect},
		nsIndex:    map[string]int{},
		tableIndex: map[string]map[string]int{},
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
	starters  map[string]bool
	schema    Schema
	nsIndex   map[string]int
	// tableIndex maps namespace -> table -> position in Names[i].Tables, so
	// duplicate checks and ALTER lookups stay O(1) for wide catalogs.
	tableIndex map[string]map[string]int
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

func (p *ddlParser) acceptOne(words ...string) bool {
	for _, w := range words {
		if p.acceptWord(w) {
			return true
		}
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
		case p.atWord("use"):
			err = p.parseUse()
		case p.atWord("comment") || p.atWord("grant") || p.atWord("revoke") || p.atWord("set"):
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

// parseUse sets the default namespace for MySQL scripts (USE app;).
func (p *ddlParser) parseUse() error {
	p.next() // USE
	name, err := p.ident()
	if err != nil {
		return err
	}
	if p.dialect != "mysql" {
		return p.errf(p.toks[p.pos-1], "USE is only supported for mysql")
	}
	p.defaultNS = name
	return nil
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
		p.atWord("rule"), p.atWord("temporary"), p.atWord("temp"), p.atWord("unlogged"),
		p.atWord("user"), p.atWord("role"):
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
		switch {
		case p.isTableConstraintStart():
			if err := p.parseTableConstraint(&t); err != nil {
				return err
			}
		case p.isIndexElementStart():
			if err := p.parseIndexElement(); err != nil {
				return err
			}
		default:
			if err := p.parseColumn(&t); err != nil {
				return err
			}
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
	if err := p.parseTableOptions(); err != nil {
		return err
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
	t := p.cur()
	if t.kind != ddlTokWord {
		return false
	}
	switch strings.ToLower(t.text) {
	case "constraint", "primary", "unique", "foreign", "check", "exclude":
		return true
	}
	return false
}

// isIndexElementStart reports MySQL KEY/INDEX/... table elements, which carry
// no information the generator uses and are parsed only to be skipped.
func (p *ddlParser) isIndexElementStart() bool {
	if p.dialect != "mysql" {
		return false
	}
	t := p.cur()
	if t.kind != ddlTokWord {
		return false
	}
	switch strings.ToLower(t.text) {
	case "key", "index", "fulltext", "spatial":
		return true
	}
	return false
}

func (p *ddlParser) parseIndexElement() error {
	p.acceptOne("fulltext", "spatial")
	if !p.acceptOne("key", "index") {
		return p.errf(p.cur(), "expected KEY or INDEX, got %s", p.cur().describe())
	}
	if !p.atPunct("(") {
		if _, err := p.ident(); err != nil {
			return err
		}
	}
	if p.acceptWord("using") {
		if _, err := p.ident(); err != nil {
			return err
		}
	}
	return p.skipColumnList()
}

func (p *ddlParser) addTable(ns string, t Table, at ddlToken) error {
	i, ok := p.nsIndex[ns]
	if !ok {
		i = len(p.schema.Names)
		p.nsIndex[ns] = i
		p.schema.Names = append(p.schema.Names, Namespace{Name: ns})
	}
	tables, ok := p.tableIndex[ns]
	if !ok {
		tables = map[string]int{}
		p.tableIndex[ns] = tables
	}
	if _, dup := tables[t.Name]; dup {
		return p.errf(at, "duplicate table %q in namespace %q", t.Name, ns)
	}
	tables[t.Name] = len(p.schema.Names[i].Tables)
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
			if err := p.parseConstraintModifiers(); err != nil {
				return err
			}
		case p.acceptWord("unique"):
			if p.dialect == "mysql" {
				p.acceptOne("key", "index")
			}
			t.Unique = append(t.Unique, []string{name})
			if err := p.parseConstraintModifiers(); err != nil {
				return err
			}
		case p.acceptWord("references"):
			fk, err := p.parseReferences(ForeignKey{Columns: []string{name}})
			if err != nil {
				return err
			}
			t.ForeignKeys = append(t.ForeignKeys, fk)
		case p.acceptWord("check"):
			expr, err := p.captureBalancedExpr()
			if err != nil {
				return err
			}
			t.Checks = append(t.Checks, expr)
		case p.acceptWord("generated"):
			if err := p.parseGenerated(&col); err != nil {
				return err
			}
		case p.acceptWord("collate"):
			if _, err := p.ident(); err != nil {
				return err
			}
		case p.dialect == "mysql" && p.acceptWord("auto_increment"):
			col.Identity = true
		case p.dialect == "mysql" && p.acceptWord("on"):
			if _, err := p.expectWord("update"); err != nil {
				return err
			}
			if _, err := p.captureExpr(); err != nil {
				return err
			}
		case p.dialect == "mysql" && p.acceptWord("key"):
			// inline index marker
		case p.dialect == "sqlite" && p.acceptWord("autoincrement"):
			col.Identity = true
		case (p.dialect == "oracle12" || p.dialect == "oracle11") && p.acceptOne("enable", "disable"):
			// constraint state
		case (p.dialect == "oracle12" || p.dialect == "oracle11") && p.acceptWord("using"):
			if err := p.parseUsingIndex(); err != nil {
				return err
			}
		case p.acceptOne("logging", "nologging", "compress", "nocompress", "cache", "nocache",
			"order", "noorder", "novalidate", "deferrable"):
			// Oracle constraint/storage modifiers
		case p.dialect == "oracle12" || p.dialect == "oracle11":
			// NOT DEFERRABLE in column position is consumed by the generic
			// `not` case above (and fails there unless followed by NULL);
			// constraint-position NOT DEFERRABLE is handled by
			// parseConstraintModifiers. Here only INITIALLY <x> can appear.
			if p.acceptWord("initially") {
				if _, err := p.ident(); err != nil {
					return err
				}
				break loop
			}
			break loop
		default:
			break loop
		}
	}
	t.Columns = append(t.Columns, col)
	return nil
}

// parseConstraintModifiers consumes Oracle/MySQL suffixes after PRIMARY KEY or
// UNIQUE that carry no schema information for codegen.
func (p *ddlParser) parseConstraintModifiers() error {
	for {
		switch {
		case p.acceptWord("using"):
			if err := p.parseUsingIndex(); err != nil {
				return err
			}
		case p.acceptOne("enable", "disable", "logging", "nologging", "compress", "nocompress",
			"cache", "nocache", "order", "noorder", "novalidate", "deferrable"):
		case p.acceptWord("not"):
			if _, err := p.expectWord("deferrable"); err != nil {
				return err
			}
		case p.acceptWord("initially"):
			if _, err := p.ident(); err != nil {
				return err
			}
		case p.dialect == "mysql" && p.acceptOne("key", "index"):
		case p.dialect == "sqlite" && p.acceptWord("autoincrement"):
		default:
			return nil
		}
	}
}

func (p *ddlParser) parseUsingIndex() error {
	if !p.acceptWord("index") {
		return p.errf(p.cur(), "expected INDEX after USING, got %s", p.cur().describe())
	}
	if p.atPunct("(") {
		return p.skipBalancedParens()
	}
	if p.cur().kind == ddlTokWord || p.cur().kind == ddlTokIdent {
		if !p.atWord("tablespace") {
			if _, err := p.ident(); err != nil {
				return err
			}
			if !p.atWord("tablespace") {
				return nil
			}
		}
	}
	if p.acceptWord("tablespace") {
		if _, err := p.ident(); err != nil {
			return err
		}
	}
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
		if err := p.parseConstraintModifiers(); err != nil {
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
		if err := p.parseConstraintModifiers(); err != nil {
			return err
		}
	case p.acceptWord("unique"):
		p.acceptOne("key", "index")
		if p.dialect == "mysql" && !p.atPunct("(") && (p.cur().kind == ddlTokWord || p.cur().kind == ddlTokIdent) {
			if _, err := p.ident(); err != nil {
				return err
			}
		}
		cols, err := p.parseColumnList()
		if err != nil {
			return err
		}
		t.Unique = append(t.Unique, cols)
		if err := p.parseConstraintModifiers(); err != nil {
			return err
		}
	case p.acceptWord("foreign"):
		if _, err := p.expectWord("key"); err != nil {
			return err
		}
		if p.dialect == "mysql" && !p.atPunct("(") {
			if _, err := p.ident(); err != nil {
				return err
			}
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
		expr, err := p.captureBalancedExpr()
		if err != nil {
			return err
		}
		t.Checks = append(t.Checks, expr)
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

// parseColumnList parses "(col [, col]...)" and tolerates MySQL prefix lengths
// (col(10)), ASC/DESC and functional key parts.
func (p *ddlParser) parseColumnList() ([]string, error) {
	if err := p.expectPunct("("); err != nil {
		return nil, err
	}
	var cols []string
	for {
		if p.cur().kind == ddlTokWord || p.cur().kind == ddlTokIdent {
			name, err := p.ident()
			if err != nil {
				return nil, err
			}
			cols = append(cols, name)
		} else if p.atPunct("(") {
			// functional key part: ((expr))
			if err := p.skipBalancedParens(); err != nil {
				return nil, err
			}
		} else {
			return nil, p.errf(p.cur(), "expected a column name, got %s", p.cur().describe())
		}
		if p.atPunct("(") {
			if err := p.skipBalancedParens(); err != nil {
				return nil, err
			}
		}
		p.acceptOne("asc", "desc")
		if p.acceptPunct(",") {
			continue
		}
		if err := p.expectPunct(")"); err != nil {
			return nil, err
		}
		return cols, nil
	}
}

func (p *ddlParser) skipColumnList() error {
	_, err := p.parseColumnList()
	return err
}

// parseTableOptions consumes dialect-specific physical table options after the
// closing paren. Unknown options fail closed.
func (p *ddlParser) parseTableOptions() error {
	for !p.atStatementEnd() {
		switch p.dialect {
		case "mysql":
			if err := p.parseMySQLTableOption(); err != nil {
				return err
			}
		case "sqlite":
			if !p.acceptOne("strict", "without") {
				return p.errf(p.cur(), "unsupported table option %s", p.cur().describe())
			}
			if p.atWord("rowid") {
				if _, err := p.expectWord("rowid"); err != nil {
					return err
				}
			}
		case "oracle12", "oracle11":
			if err := p.parseOracleTableOption(); err != nil {
				return err
			}
		default:
			return p.errf(p.cur(), "unsupported table option %s", p.cur().describe())
		}
	}
	return nil
}

func (p *ddlParser) parseMySQLTableOption() error {
	switch {
	case p.acceptOne("engine", "charset", "collate", "auto_increment", "comment",
		"row_format", "key_block_size", "stats_persistent", "stats_auto_recalc",
		"pack_keys", "checksum", "delay_key_write", "tablespace", "compression", "encryption"):
		if !p.acceptPunct("=") {
			return p.errf(p.cur(), "expected '=' after table option")
		}
		return p.skipOptionValue()
	case p.acceptWord("default"):
		switch {
		case p.acceptOne("charset", "collate"):
		case p.acceptWord("character"):
			if _, err := p.expectWord("set"); err != nil {
				return err
			}
		default:
			return p.errf(p.cur(), "unsupported table option DEFAULT %s", p.cur().describe())
		}
		if !p.acceptPunct("=") {
			return p.errf(p.cur(), "expected '=' after table option")
		}
		return p.skipOptionValue()
	case p.acceptOne("character"):
		if _, err := p.expectWord("set"); err != nil {
			return err
		}
		if !p.acceptPunct("=") {
			return p.errf(p.cur(), "expected '=' after CHARACTER SET")
		}
		return p.skipOptionValue()
	default:
		return p.errf(p.cur(), "unsupported table option %s", p.cur().describe())
	}
}

func (p *ddlParser) skipOptionValue() error {
	t := p.cur()
	switch t.kind {
	case ddlTokWord, ddlTokIdent, ddlTokString, ddlTokNumber:
		p.pos++
		return nil
	default:
		return p.errf(t, "expected an option value, got %s", t.describe())
	}
}

func (p *ddlParser) parseOracleTableOption() error {
	switch {
	case p.acceptWord("segment"):
		if _, err := p.expectWord("creation"); err != nil {
			return err
		}
		if !p.acceptOne("immediate", "deferred") {
			return p.errf(p.cur(), "expected IMMEDIATE or DEFERRED")
		}
		return nil
	case p.acceptOne("pctfree", "pctused", "initrans", "maxtrans", "parallel", "logging",
		"nologging", "compress", "nocompress", "cache", "nocache", "monitoring", "nomonitoring",
		"enable", "disable"):
		if p.cur().kind == ddlTokNumber || p.cur().kind == ddlTokWord && p.atWord("row") {
			p.pos++
			if p.atWord("movement") {
				p.pos++
			}
		}
		return nil
	case p.acceptWord("storage"):
		return p.skipBalancedParens()
	case p.acceptWord("tablespace"):
		_, err := p.ident()
		return err
	case p.acceptWord("organization"):
		if p.atWord("external") {
			return p.errf(p.cur(), "ORGANIZATION EXTERNAL is not supported")
		}
		if !p.acceptOne("index", "heap") {
			return p.errf(p.cur(), "expected INDEX or HEAP after ORGANIZATION")
		}
		return nil
	default:
		return p.errf(p.cur(), "unsupported table option %s", p.cur().describe())
	}
}

// captureType returns the verbatim type text (collapsed whitespace) up to the
// first top-level constraint starter, comma, closing paren or statement end.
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
			if t.kind == ddlTokPunct && (t.text == "," || t.text == ")" || t.text == ";") {
				break
			}
			if t.kind == ddlTokWord && p.starters[strings.ToLower(t.text)] {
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
// top-level constraint starter, comma, closing paren or statement end.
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
			if t.kind == ddlTokPunct && (t.text == "," || t.text == ")" || t.text == ";") {
				break
			}
			if t.kind == ddlTokWord && p.starters[strings.ToLower(t.text)] {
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

// captureBalancedExpr returns the verbatim source text of a parenthesized
// expression, including the surrounding parens, from the current `(` through
// the matching `)`. Used for CHECK constraint expressions.
func (p *ddlParser) captureBalancedExpr() (string, error) {
	start := p.cur()
	if start.kind != ddlTokPunct || start.text != "(" {
		return "", p.errf(start, "expected (")
	}
	startIdx := p.pos
	depth := 1
	p.pos++
	lastIdx := startIdx
	for depth > 0 {
		t := p.cur()
		if t.kind == ddlTokEOF {
			return "", p.errf(t, "unbalanced parentheses")
		}
		if t.kind == ddlTokPunct {
			switch t.text {
			case "(":
				depth++
			case ")":
				depth--
			}
		}
		lastIdx = p.pos
		p.pos++
	}
	raw := string(p.src[p.toks[startIdx].start:p.toks[lastIdx].end])
	return collapseSpace(raw), nil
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

// fold applies the dialect's unquoted-identifier folding.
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
	if p.defaultNS == "" {
		return "", "", at, p.errf(at, "unqualified table %q needs a namespace prefix for dialect %q", first, p.dialect)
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
	nsIdx, ok := p.nsIndex[ns]
	if !ok {
		return p.errf(at, "ALTER TABLE %q: unknown table", table)
	}
	tIdx, ok := p.tableIndex[ns][table]
	if !ok {
		return p.errf(at, "ALTER TABLE %q: unknown table", table)
	}
	tbl := &p.schema.Names[nsIdx].Tables[tIdx]

	switch {
	case p.acceptWord("add"):
		p.acceptWord("column")
		return p.parseColumn(tbl)
	case p.acceptWord("drop"):
		p.acceptWord("column")
		name, err := p.ident()
		if err != nil {
			return err
		}
		// Remove the column from the table if it exists.
		for i, c := range tbl.Columns {
			if c.Name == name {
				tbl.Columns = append(tbl.Columns[:i], tbl.Columns[i+1:]...)
				break
			}
		}
		// Consume optional CASCADE/RESTRICT.
		p.acceptOne("cascade", "restrict")
		return nil
	case p.acceptWord("alter"):
		p.acceptWord("column")
		name, err := p.ident()
		if err != nil {
			return err
		}
		// Find the column index.
		colIdx := -1
		for i, c := range tbl.Columns {
			if c.Name == name {
				colIdx = i
				break
			}
		}
		if colIdx < 0 {
			return p.errf(at, "ALTER TABLE %q: unknown column %q", table, name)
		}
		switch {
		case p.acceptWord("type"):
			sqlType, err := p.captureType(fmt.Sprintf("column %q", name))
			if err != nil {
				return err
			}
			tbl.Columns[colIdx].SQLType = sqlType
		case p.acceptWord("set"):
			if p.acceptWord("default") {
				def, err := p.captureExpr()
				if err != nil {
					return err
				}
				tbl.Columns[colIdx].Default = def
			} else if p.acceptWord("not") {
				if _, err := p.expectWord("null"); err != nil {
					return err
				}
				tbl.Columns[colIdx].Nullable = false
			} else {
				return p.errf(p.cur(), "unsupported ALTER COLUMN SET %s", p.cur().describe())
			}
		case p.acceptWord("drop"):
			if p.acceptWord("default") {
				tbl.Columns[colIdx].Default = ""
			} else if p.acceptWord("not") {
				if _, err := p.expectWord("null"); err != nil {
					return err
				}
				tbl.Columns[colIdx].Nullable = true
			} else {
				return p.errf(p.cur(), "unsupported ALTER COLUMN DROP %s", p.cur().describe())
			}
		default:
			return p.errf(p.cur(), "unsupported ALTER COLUMN %s", p.cur().describe())
		}
		return nil
	case p.acceptWord("rename"):
		if p.acceptWord("column") {
			oldName, err := p.ident()
			if err != nil {
				return err
			}
			if !p.acceptWord("to") {
				return p.errf(p.cur(), "expected TO after RENAME COLUMN")
			}
			newName, err := p.ident()
			if err != nil {
				return err
			}
			for i, c := range tbl.Columns {
				if c.Name == oldName {
					tbl.Columns[i].Name = newName
					break
				}
			}
			// Update PK/Unique/FK references too.
			for i, pk := range tbl.PrimaryKey {
				if pk == oldName {
					tbl.PrimaryKey[i] = newName
				}
			}
			for _, group := range tbl.Unique {
				for i, col := range group {
					if col == oldName {
						group[i] = newName
					}
				}
			}
			for i := range tbl.ForeignKeys {
				for j := range tbl.ForeignKeys[i].Columns {
					if tbl.ForeignKeys[i].Columns[j] == oldName {
						tbl.ForeignKeys[i].Columns[j] = newName
					}
				}
			}
			return nil
		}
		if p.acceptWord("to") {
			newName, err := p.ident()
			if err != nil {
				return err
			}
			if _, dup := p.tableIndex[ns][newName]; dup {
				return p.errf(at, "duplicate table %q in namespace %q", newName, ns)
			}
			// Keep the table index in sync, or later statements that use the
			// new name fail with "unknown table" (and the old name keeps
			// shadowing CREATE TABLE as a phantom duplicate).
			delete(p.tableIndex[ns], table)
			p.tableIndex[ns][newName] = tIdx
			tbl.Name = newName
			return nil
		}
		return p.errf(p.cur(), "expected COLUMN or TO after RENAME")
	default:
		return p.errf(p.cur(), "unsupported ALTER TABLE %s", p.cur().describe())
	}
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

// collapseSpace trims collapsed whitespace runs to a single space.
func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }
