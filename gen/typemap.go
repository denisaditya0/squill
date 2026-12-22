package gen

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

// TypeMapDefault* are the accepted values of a type map's "default" key.
const (
	DefaultAlias = "alias" // unknown SQL type -> generated []byte alias
	DefaultBytes = "bytes" // unknown SQL type -> plain []byte
)

// TypeEntry maps one SQL type name to a Go type. Lookup is by normalized
// name; a parenthesized suffix is ignored, so "numeric(12,2)" resolves to the
// "numeric" entry.
type TypeEntry struct {
	SQL     string   `json:"sql"`
	Go      string   `json:"go"`
	Imports []string `json:"imports,omitempty"`
}

// TypeMap is the data-driven SQL -> Go mapping for one dialect
// (catalog/codegen/<dialect>.json).
type TypeMap struct {
	Dialect string      `json:"dialect"`
	Note    string      `json:"note,omitempty"`
	Default string      `json:"default,omitempty"`
	Types   []TypeEntry `json:"types"`

	bySQL map[string]TypeEntry
	// norm caches raw SQL type -> normalized lookup key, so repeated column
	// types (the common case) are normalized once. Safe for concurrent use.
	norm sync.Map
}

// allowedImports are the stdlib packages generated code may import. Anything
// else is rejected so generated files cannot acquire surprise dependencies.
var allowedImports = map[string]bool{
	"database/sql":  true,
	"encoding/json": true,
	"time":          true,
}

// ParseTypeMap decodes and validates a type map document.
func ParseTypeMap(data []byte) (*TypeMap, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var m TypeMap
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("type map: %w", err)
	}
	if err := dec.Decode(new(any)); err != io.EOF {
		return nil, fmt.Errorf("type map: unexpected trailing data")
	}
	if m.Dialect == "" {
		return nil, fmt.Errorf("type map: missing dialect")
	}
	switch m.Default {
	case "":
		m.Default = DefaultAlias
	case DefaultAlias, DefaultBytes:
	default:
		return nil, fmt.Errorf("type map: unknown default %q (want %q or %q)", m.Default, DefaultAlias, DefaultBytes)
	}
	if len(m.Types) == 0 {
		return nil, fmt.Errorf("type map: no types")
	}
	m.bySQL = make(map[string]TypeEntry, len(m.Types))
	for i, e := range m.Types {
		if e.SQL == "" || e.Go == "" {
			return nil, fmt.Errorf("type map: types[%d]: missing sql or go", i)
		}
		if !validGoTypeExpr(e.Go) {
			return nil, fmt.Errorf("type map: types[%d] (%s): invalid Go type %q", i, e.SQL, e.Go)
		}
		key := normalizeType(e.SQL)
		if _, dup := m.bySQL[key]; dup {
			return nil, fmt.Errorf("type map: duplicate type %q", e.SQL)
		}
		for _, imp := range e.Imports {
			if !allowedImports[imp] {
				return nil, fmt.Errorf("type map: types[%d] (%s): import %q is not allowed", i, e.SQL, imp)
			}
		}
		e.Imports = append([]string(nil), e.Imports...)
		m.bySQL[key] = e
	}
	return &m, nil
}

// LoadTypeMap reads and validates a type map file.
func LoadTypeMap(path string) (*TypeMap, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	m, err := ParseTypeMap(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return m, nil
}

// Lookup resolves one SQL type. Arrays ("[]" suffix, up to three dimensions)
// resolve through their element type.
func (m *TypeMap) Lookup(sqlType string) (goType string, imports []string, ok bool) {
	trimmed := strings.TrimSpace(sqlType)
	key, cached := m.norm.Load(trimmed)
	var base string
	if cached {
		base = key.(string)
	} else {
		base = normalizeType(trimmed)
		m.norm.Store(trimmed, base)
	}
	dims := 0
	for strings.HasSuffix(base, "[]") {
		base = strings.TrimSpace(strings.TrimSuffix(base, "[]"))
		dims++
	}
	e, ok := m.bySQL[base]
	if !ok {
		return "", nil, false
	}
	out := e.Go
	if dims > 0 {
		out = strings.Repeat("[]", dims) + out
	}
	return out, e.Imports, true
}

// Unknown returns the fallback Go type for an unmapped SQL type and the name
// of the []byte alias that has to be declared, if any. Arrays resolve through
// their element type; the alias itself is always a scalar []byte.
func (m *TypeMap) Unknown(sqlType string) (goType, alias string) {
	t := strings.TrimSpace(sqlType)
	dims := 0
	for strings.HasSuffix(t, "[]") {
		t = strings.TrimSpace(strings.TrimSuffix(t, "[]"))
		dims++
	}
	if m.Default == DefaultBytes {
		return strings.Repeat("[]", dims) + "[]byte", ""
	}
	alias = aliasName(t)
	return strings.Repeat("[]", dims) + alias, alias
}

// normalizeType lowercases, collapses whitespace and drops a parenthesized
// suffix: "TIMESTAMP  (6) WITH TIME ZONE" -> "timestamp with time zone",
// "numeric(12,2)" -> "numeric".
func normalizeType(in string) string {
	s := collapseSpace(strings.ToLower(in))
	for {
		open := strings.IndexByte(s, '(')
		if open < 0 {
			return s
		}
		closing := strings.IndexByte(s[open:], ')')
		if closing < 0 {
			return s
		}
		s = collapseSpace(s[:open] + " " + s[open+closing+1:])
	}
}

func collapseSpace(s string) string { return strings.Join(strings.Fields(s), " ") }

func stripArraySuffix(s string) string {
	for strings.HasSuffix(s, "[]") {
		s = strings.TrimSpace(strings.TrimSuffix(s, "[]"))
	}
	return s
}

// validGoTypeExpr accepts the small type-expression language a type map may
// emit: identifiers (optionally package-qualified), [] / * prefixes and one
// generic argument bracket ([...]) whose argument is validated recursively.
// It exists so a tampered map file cannot inject arbitrary Go declarations.
func validGoTypeExpr(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t\r\n;`") {
		return false
	}
	for {
		switch {
		case strings.HasPrefix(s, "[]"):
			s = s[2:]
			continue
		case strings.HasPrefix(s, "*"):
			s = s[1:]
			continue
		}
		break
	}
	i := 0
	ident := func() bool {
		start := i
		for i < len(s) && s[i] != '.' && s[i] != '[' && s[i] != ']' {
			c := s[i]
			if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
				return false
			}
			i++
		}
		if i == start || s[start] >= '0' && s[start] <= '9' {
			return false
		}
		return !goKeywords[s[start:i]]
	}
	if !ident() {
		return false
	}
	if i < len(s) && s[i] == '.' {
		i++
		if !ident() {
			return false
		}
	}
	if i < len(s) && s[i] == '[' {
		i++
		start := i
		depth := 1
		for i < len(s) && depth > 0 {
			switch s[i] {
			case '[':
				depth++
			case ']':
				depth--
			}
			i++
		}
		if depth != 0 {
			return false
		}
		inner := s[start : i-1]
		if !validGoTypeExpr(inner) {
			return false
		}
	}
	return i == len(s)
}
