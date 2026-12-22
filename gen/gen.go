package gen

import (
	"bytes"
	"fmt"
	"go/format"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Null handling styles for nullable columns.
const (
	// NullStylePointer renders *T (default); slices and JSON stay as-is.
	NullStylePointer = "pointer"
	// NullStyleSQL renders sql.Null[T].
	NullStyleSQL = "sql"
)

// squillImport is always present in generated files.
const squillImport = "github.com/denisaditya0/squill"

// Config controls generation. It is internal in 0.3.0; it becomes the frozen
// public squill/gen.Config when the package is promoted.
type Config struct {
	Dialect   string   // must match the schema and type map
	Package   string   // Go package name for the generated file
	Out       string   // output directory (used by the CLI, not by Generate)
	Schema    []string // namespace patterns (path.Match)
	Tables    []string // table patterns (path.Match; may be schema-qualified)
	Exclude   []string // excluded table patterns
	Rows      bool     // emit row structs for exec.StructScan
	RowSuffix string   // struct name suffix (default "Row")
	NullStyle string   // NullStylePointer | NullStyleSQL
	Strict    bool     // unknown SQL types are errors instead of warnings
	TypeMap   *TypeMap // required

	// Live introspection (0.3.4): Run uses these to reach a database through
	// database/sql. The driver is linked by the caller, never by squill.
	Driver  string        // database/sql driver name, e.g. "pgx"
	DSN     string        // "env:NAME" or "file:PATH"; literal DSNs are rejected
	Timeout time.Duration // default 30s
	Warnf   func(format string, args ...any)
}

type generator struct {
	cfg     Config
	tm      *TypeMap
	imports map[string]bool
	// ids maps a generated package-level identifier to a description, so
	// collisions report both sources instead of silently overwriting.
	ids map[string]string
	// aliases maps alias name -> source SQL type.
	aliases map[string]string
	// multi reports whether more than one namespace is rendered.
	multi bool
}

type tableOut struct {
	ns      string
	varName string
	rowName string
	table   Table
	fields  []fieldOut
}

type fieldOut struct {
	name     string // table-prefixed field var name (schema.go)
	rowField string // struct field name (rows.go)
	column   string // SQL column name, used for the db tag
	goType   string
	imports  []string
}

// Generate renders the schema as generated Go source. It returns file name ->
// content plus warnings (unmapped types, ignored constructs). Output is
// deterministic: the same Schema, Config and TypeMap always produce the same
// bytes, and the result is formatted with go/format.
func Generate(s Schema, cfg Config) (map[string][]byte, []string, error) {
	if cfg.TypeMap == nil {
		return nil, nil, fmt.Errorf("gen: missing type map")
	}
	if err := validPackage(cfg.Package); err != nil {
		return nil, nil, err
	}
	if cfg.Rows {
		if cfg.RowSuffix == "" {
			cfg.RowSuffix = "Row"
		}
		if !validRowSuffix(cfg.RowSuffix) {
			return nil, nil, fmt.Errorf("gen: invalid row struct suffix %q", cfg.RowSuffix)
		}
	}
	if cfg.Dialect == "" {
		return nil, nil, fmt.Errorf("gen: missing dialect")
	}
	if err := s.Validate(); err != nil {
		return nil, nil, err
	}
	if s.Dialect != cfg.Dialect {
		return nil, nil, fmt.Errorf("gen: schema dialect %q does not match config dialect %q", s.Dialect, cfg.Dialect)
	}
	if cfg.TypeMap.Dialect != cfg.Dialect {
		return nil, nil, fmt.Errorf("gen: type map dialect %q does not match config dialect %q", cfg.TypeMap.Dialect, cfg.Dialect)
	}
	if cfg.NullStyle == "" {
		cfg.NullStyle = NullStylePointer
	}
	switch cfg.NullStyle {
	case NullStylePointer, NullStyleSQL:
	default:
		return nil, nil, fmt.Errorf("gen: unknown null style %q (want %q or %q)", cfg.NullStyle, NullStylePointer, NullStyleSQL)
	}

	g := &generator{
		cfg:     cfg,
		tm:      cfg.TypeMap,
		imports: map[string]bool{squillImport: true},
		ids:     make(map[string]string),
		aliases: make(map[string]string),
	}
	kept := filter(s, Filter{Schemas: cfg.Schema, Tables: cfg.Tables, Exclude: cfg.Exclude})
	if len(kept) == 0 {
		return nil, nil, fmt.Errorf("gen: no tables matched the filters")
	}

	var warnings []string
	tables := make([]tableOut, 0, len(kept))
	g.multi = len(kept) > 1
	for _, ns := range kept {
		for _, t := range ns.Tables {
			out, warns, err := g.table(ns.Name, t, g.multi)
			if err != nil {
				return nil, nil, err
			}
			warnings = append(warnings, warns...)
			tables = append(tables, out)
		}
	}

	src, err := g.render(tables)
	if err != nil {
		return nil, nil, err
	}
	files := map[string][]byte{"schema.go": src}
	if g.cfg.Rows {
		rows, err := g.renderRows(tables)
		if err != nil {
			return nil, nil, err
		}
		files["rows.go"] = rows
	}
	return files, warnings, nil
}

// filter keeps matching namespaces/tables in deterministic order.
func filter(s Schema, f Filter) []Namespace {
	out := make([]Namespace, 0, len(s.Names))
	for _, ns := range s.Names {
		if !f.KeepNamespace(ns.Name) {
			continue
		}
		kept := Namespace{Name: ns.Name}
		for _, t := range ns.Tables {
			if f.KeepTable(ns.Name, t.Name) {
				kept.Tables = append(kept.Tables, t)
			}
		}
		if len(kept.Tables) > 0 {
			sort.Slice(kept.Tables, func(i, j int) bool { return kept.Tables[i].Name < kept.Tables[j].Name })
			out = append(out, kept)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (g *generator) table(ns string, t Table, multiNamespace bool) (tableOut, []string, error) {
	varName := goName(t.Name)
	if multiNamespace {
		varName = goName(ns) + varName
	}
	if varName == "" {
		return tableOut{}, nil, fmt.Errorf("gen: cannot derive a Go name for table %q", t.Name)
	}
	if err := g.reserve(varName, func() string { return "table " + strconv.Quote(ns) + "." + strconv.Quote(t.Name) }); err != nil {
		return tableOut{}, nil, err
	}
	out := tableOut{ns: ns, varName: varName, table: t, fields: make([]fieldOut, 0, len(t.Columns))}
	if g.cfg.Rows {
		out.rowName = varName + g.cfg.RowSuffix
		if err := g.reserve(out.rowName, func() string { return "row struct for table " + strconv.Quote(ns) + "." + strconv.Quote(t.Name) }); err != nil {
			return tableOut{}, nil, err
		}
	}
	var warnings []string
	rowIDs := map[string]bool{}
	for _, col := range t.Columns {
		colGo := goName(col.Name)
		fieldName := varName + colGo
		if fieldName == varName {
			return tableOut{}, nil, fmt.Errorf("gen: cannot derive a Go name for column %q of %q.%q", col.Name, ns, t.Name)
		}
		if err := g.reserve(fieldName, func() string {
			return "column " + strconv.Quote(ns) + "." + strconv.Quote(t.Name) + "." + strconv.Quote(col.Name)
		}); err != nil {
			return tableOut{}, nil, err
		}
		goType, imports, warn, err := g.columnType(ns, t.Name, col)
		if err != nil {
			return tableOut{}, nil, err
		}
		if warn != "" {
			warnings = append(warnings, warn)
		}
		for _, imp := range imports {
			g.imports[imp] = true
		}
		field := fieldOut{name: fieldName, column: col.Name, goType: goType, imports: imports}
		if g.cfg.Rows {
			field.rowField = colGo
			if field.rowField == "" {
				return tableOut{}, nil, fmt.Errorf("gen: cannot derive a Go name for column %q of %q.%q", col.Name, ns, t.Name)
			}
			if rowIDs[field.rowField] {
				return tableOut{}, nil, fmt.Errorf("gen: %q.%q: field name %q collides with another column", ns, t.Name, field.rowField)
			}
			rowIDs[field.rowField] = true
		}
		out.fields = append(out.fields, field)
	}
	return out, warnings, nil
}

func (g *generator) columnType(ns, table string, col Column) (string, []string, string, error) {
	if goType, imps, ok := g.tm.Lookup(col.SQLType); ok {
		goType, wrapImports := g.wrapNullable(goType, col.Nullable)
		return goType, append(append([]string(nil), imps...), wrapImports...), "", nil
	}
	if g.cfg.Strict {
		return "", nil, "", fmt.Errorf("gen: unknown SQL type %q for %q.%q.%q (strict mode)", col.SQLType, ns, table, col.Name)
	}
	goType, alias := g.tm.Unknown(col.SQLType)
	if alias != "" {
		base := stripArraySuffix(strings.TrimSpace(col.SQLType))
		if prev, ok := g.aliases[alias]; ok {
			if prev != base {
				return "", nil, "", fmt.Errorf("gen: SQL types %q and %q both map to alias %q", prev, base, alias)
			}
		} else {
			if err := g.reserve(alias, func() string { return "type alias for SQL type " + base }); err != nil {
				return "", nil, "", err
			}
			g.aliases[alias] = base
		}
	}
	warn := fmt.Sprintf("unknown SQL type %q for %q.%q.%q (generated as %s)", col.SQLType, ns, table, col.Name, goType)
	goType, wrapImports := g.wrapNullable(goType, col.Nullable)
	return goType, wrapImports, warn, nil
}

func (g *generator) wrapNullable(goType string, nullable bool) (string, []string) {
	if !nullable || isNilable(goType) {
		return goType, nil
	}
	if g.cfg.NullStyle == NullStyleSQL {
		return "sql.Null[" + goType + "]", []string{"database/sql"}
	}
	return "*" + goType, nil
}

func (g *generator) reserve(name string, desc func() string) error {
	if prev, ok := g.ids[name]; ok {
		return fmt.Errorf("gen: generated identifier %q collides (%s and %s)", name, prev, desc())
	}
	g.ids[name] = desc()
	return nil
}

func (g *generator) render(tables []tableOut) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by squill-gen. DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", g.cfg.Package)

	var stdlib, third []string
	for imp := range g.imports {
		if imp == squillImport {
			third = append(third, imp)
			continue
		}
		if isStdlibImport(imp) {
			stdlib = append(stdlib, imp)
		} else {
			third = append(third, imp)
		}
	}
	sort.Strings(stdlib)
	sort.Strings(third)
	switch {
	case len(stdlib) == 0 && len(third) == 1:
		fmt.Fprintf(&b, "import %q\n\n", third[0])
	case len(stdlib) == 0:
		b.WriteString("import (\n")
		for _, imp := range third {
			fmt.Fprintf(&b, "\t%q\n", imp)
		}
		b.WriteString(")\n\n")
	default:
		b.WriteString("import (\n")
		for _, imp := range stdlib {
			fmt.Fprintf(&b, "\t%q\n", imp)
		}
		b.WriteString("\n")
		for _, imp := range third {
			fmt.Fprintf(&b, "\t%q\n", imp)
		}
		b.WriteString(")\n\n")
	}

	if len(g.aliases) > 0 {
		b.WriteString("// Native SQL types without a Go mapping are declared as byte-slice aliases.\n")
		names := make([]string, 0, len(g.aliases))
		for name := range g.aliases {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintf(&b, "type %s []byte\n", name)
		}
		b.WriteString("\n")
	}

	for _, t := range tables {
		fmt.Fprintf(&b, "var %s = squill.NewTable(%q)", t.varName, t.table.Name)
		if needsQualifier(g.cfg.Dialect, t.ns, g.multi) {
			fmt.Fprintf(&b, ".InSchema(%q)", t.ns)
		}
		b.WriteString("\n\nvar (\n")
		for _, f := range t.fields {
			fmt.Fprintf(&b, "\t%s = squill.NewField[%s](%s, %q)\n", f.name, f.goType, t.varName, f.column)
		}
		b.WriteString(")\n\n")
	}

	out, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gen: generated invalid Go: %w", err)
	}
	return out, nil
}

// needsQualifier reports whether a table var must carry InSchema. With a
// single namespace the default schema is implicit; for MySQL/Oracle the
// database/schema name is environment-specific, so it is never baked in when
// the schema is unambiguous.
func needsQualifier(dialect, ns string, multi bool) bool {
	if multi {
		return true
	}
	switch dialect {
	case "mysql", "oracle12", "oracle11":
		return false
	}
	return ns != defaultSchema(dialect)
}

func defaultSchema(dialect string) string {
	switch dialect {
	case "postgresql":
		return "public"
	case "sqlite":
		return "main"
	}
	return ""
}

func validPackage(name string) error {
	if name == "" {
		return fmt.Errorf("gen: missing package name")
	}
	if name == "_" {
		return fmt.Errorf("gen: package name %q is not a valid Go identifier", name)
	}
	// shadow the always-present squill import or a stdlib import a mapped type
	// can pull in.
	switch name {
	case "squill", "time", "sql", "json":
		return fmt.Errorf("gen: package name %q would shadow an imported package", name)
	}
	if goKeywords[name] {
		return fmt.Errorf("gen: package name %q is a Go keyword", name)
	}
	for i, r := range name {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9' && i > 0:
		default:
			return fmt.Errorf("gen: invalid package name %q", name)
		}
	}
	return nil
}

var goKeywords = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
}

// renderRows emits rows.go: one struct per table with `db` tags matching
// exec.StructScan's contract (`db:"column"` name matching).
func (g *generator) renderRows(tables []tableOut) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString("// Code generated by squill-gen. DO NOT EDIT.\n\n")
	fmt.Fprintf(&b, "package %s\n\n", g.cfg.Package)

	imports := map[string]bool{}
	for _, t := range tables {
		for _, f := range t.fields {
			for _, imp := range f.imports {
				imports[imp] = true
			}
		}
	}
	if len(imports) > 0 {
		names := make([]string, 0, len(imports))
		for imp := range imports {
			names = append(names, imp)
		}
		sort.Strings(names)
		b.WriteString("import (\n")
		for _, imp := range names {
			fmt.Fprintf(&b, "\t%q\n", imp)
		}
		b.WriteString(")\n\n")
	}

	for _, t := range tables {
		qualified := t.ns + "." + t.table.Name
		fmt.Fprintf(&b, "// %s is a row of %q.\n", t.rowName, qualified)
		fmt.Fprintf(&b, "type %s struct {\n", t.rowName)
		for _, f := range t.fields {
			fmt.Fprintf(&b, "\t%s %s %s\n", f.rowField, f.goType, tagLiteral("db:"+strconv.Quote(f.column)))
		}
		b.WriteString("}\n\n")
	}

	out, err := format.Source(b.Bytes())
	if err != nil {
		return nil, fmt.Errorf("gen: generated invalid Go: %w", err)
	}
	return out, nil
}

// tagLiteral renders a struct tag. Backquoted raw literals are the convention;
// a column name containing a backtick falls back to an interpreted literal so
// the tag stays valid Go.
func tagLiteral(tag string) string {
	if strings.ContainsRune(tag, '`') {
		return strconv.Quote(tag)
	}
	return "`" + tag + "`"
}

// validRowSuffix accepts letters, digits and underscores, since the suffix is
// appended to an exported CamelCase identifier.
func validRowSuffix(s string) bool {
	for _, r := range s {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}
