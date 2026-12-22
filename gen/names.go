package gen

import (
	"strings"
	"unicode"
)

// initialisms are rendered upper-case when they make up a whole snake_case
// segment ("user_id" -> "UserID"). The list is fixed so output is stable.
var initialisms = map[string]string{
	"api":   "API",
	"ascii": "ASCII",
	"cpu":   "CPU",
	"db":    "DB",
	"dns":   "DNS",
	"eof":   "EOF",
	"guid":  "GUID",
	"html":  "HTML",
	"http":  "HTTP",
	"https": "HTTPS",
	"id":    "ID",
	"io":    "IO",
	"ip":    "IP",
	"json":  "JSON",
	"jsonb": "JSONB",
	"os":    "OS",
	"sql":   "SQL",
	"ssl":   "SSL",
	"tcp":   "TCP",
	"tls":   "TLS",
	"ttl":   "TTL",
	"udp":   "UDP",
	"ui":    "UI",
	"uid":   "UID",
	"uri":   "URI",
	"url":   "URL",
	"uuid":  "UUID",
	"xml":   "XML",
}

// GoName converts an SQL identifier to an exported Go identifier:
// snake_case, kebab-case and spaced names become CamelCase, initialisms are
// upper-cased, and every non-alphanumeric run acts as a separator. Segments
// are lower-cased before titling, so output is independent of source casing.
func goName(s string) string {
	var b strings.Builder
	for _, seg := range splitSegments(s) {
		lower := strings.ToLower(seg)
		if up, ok := initialisms[lower]; ok {
			b.WriteString(up)
			continue
		}
		// Keep only Go identifier runes: lowering can introduce combining
		// marks (e.g. İ -> i + U+0307), which would make generated Go invalid.
		wrote := false
		for _, r := range lower {
			if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
				continue
			}
			if !wrote {
				b.WriteRune(unicode.ToUpper(r))
				wrote = true
				continue
			}
			b.WriteRune(r)
		}
	}
	out := b.String()
	if out == "" {
		return ""
	}
	if r := rune(out[0]); unicode.IsDigit(r) {
		out = "T" + out
	}
	return out
}

func splitSegments(s string) []string {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
	out := make([]string, 0, len(fields))
	for _, f := range fields {
		if f != "" {
			out = append(out, f)
		}
	}
	return out
}

// AliasName derives the generated []byte alias name for an unmapped SQL type:
// "ltree" -> "Ltree", "vector(3)" -> "Vector3",
// "geometry(Point,4326)" -> "GeometryPoint4326".
func aliasName(sqlType string) string {
	out := goName(sqlType)
	if out == "" {
		return "Native"
	}
	return out
}

// isNilable reports whether T can represent NULL without a pointer: slices
// (including named []byte aliases) and sql.Null[T]/json.RawMessage.
func isNilable(goType string) bool {
	switch {
	case strings.HasPrefix(goType, "[]"):
		return true
	case goType == "json.RawMessage":
		return true
	case strings.HasPrefix(goType, "sql.Null["):
		return true
	}
	return false
}

// isStdlibImport reports whether an import path belongs to the standard
// library (first path element has no dot), for grouping generated imports.
func isStdlibImport(importPath string) bool {
	first := importPath
	if i := strings.IndexByte(first, '/'); i >= 0 {
		first = first[:i]
	}
	return !strings.Contains(first, ".")
}
