package sqlcorpus

import (
	"regexp"
	"strings"
)

// extractStatements turns one upstream file into candidate SQL statements.
// Each suite needs its own pre-pass: PostgreSQL files are psql scripts, SQLite
// tests are TCL with SQL inside braces, and MySQL tests are the mysqltest DSL.
func extractStatements(src string, s Source) []string {
	var out []string
	switch s.Dialect {
	case DialectPostgreSQL:
		out = splitStatements(src, postgresDialect, ";")

	case DialectSQLite:
		for _, block := range sqliteBlocks(src) {
			out = append(out, splitStatements(block, sqliteDialect, ";")...)
		}

	case DialectMySQL:
		for _, chunk := range mysqlChunks(src) {
			clean := stripMySQLDirectives(chunk.text)
			out = append(out, splitStatements(clean, mysqlDialect, chunk.delim)...)
		}
	}
	return dedupeExact(out)
}

// dedupeExact drops statements that were found twice. A SQLite test nests SQL
// inside several brace layers, so the same statement is visited more than once;
// shape-level dedupe in Run cannot be the only defence because it would report
// every nested statement as a duplicate.
func dedupeExact(stmts []string) []string {
	seen := make(map[string]bool, len(stmts))
	out := stmts[:0]
	for _, s := range stmts {
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

// isCopyFromStdin reports whether a statement opens a psql COPY payload, whose
// following lines are data until a `\.` terminator.
func isCopyFromStdin(stmt string) bool {
	t := strings.ToLower(strings.TrimSpace(stmt))
	return strings.HasPrefix(t, "copy ") && strings.Contains(t, "stdin")
}

// skipCopyData returns the offset just past the `\.` line that ends a COPY
// payload, or len(src) when the terminator is missing.
func skipCopyData(src string, from int) int {
	for from < len(src) {
		nl := strings.IndexByte(src[from:], '\n')
		if nl < 0 {
			return len(src)
		}
		line := src[from : from+nl]
		from += nl + 1
		if strings.TrimSpace(line) == `\.` {
			return from
		}
	}
	return from
}

// sqliteBlocks returns the brace blocks of a SQLite TCL test file. Every block
// is returned, outer ones included, and nested blocks are walked separately:
// the SQL sits inside `execsql { ... }` inside `do_test ... { ... }`, and a
// block whose text merely *contains* a brace (a JSON literal, say) must still be
// scanned as SQL. Duplicates are collapsed by dedupeExact.
func sqliteBlocks(src string) []string {
	var out []string
	var walk func(from, to int)
	walk = func(from, to int) {
		for i := from; i < to; i++ {
			if src[i] != '{' {
				continue
			}
			end, ok := matchBrace(src, i, to)
			if !ok {
				continue
			}
			out = append(out, src[i+1:end])
			walk(i+1, end)
			i = end
		}
	}
	walk(0, len(src))
	return append(out, sqliteQuotedSQL(src)...)
}

// matchBrace returns the index of the brace closing the one at open, applying
// TCL's rule that a backslash escapes the next character.
func matchBrace(src string, open, to int) (int, bool) {
	depth := 0
	for i := open; i < to; i++ {
		switch src[i] {
		case '\\':
			i++
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i, true
			}
		}
	}
	return 0, false
}

var sqliteQuotedExecRe = regexp.MustCompile(`\b(?:execsql2?|catchsql)[\t ]+"`)

// sqliteQuotedSQL picks up the `execsql "..."` form, which TCL backslash- and
// variable-substitutes before the SQL is parsed.
func sqliteQuotedSQL(src string) []string {
	var out []string
	for _, loc := range sqliteQuotedExecRe.FindAllStringIndex(src, -1) {
		start := loc[1]
		var b strings.Builder
		closed := false
		for i := start; i < len(src); i++ {
			c := src[i]
			if c == '\\' && i+1 < len(src) {
				b.WriteByte(src[i+1])
				i++
				continue
			}
			if c == '"' {
				closed = true
				break
			}
			if c == '\n' {
				break
			}
			b.WriteByte(c)
		}
		if closed {
			out = append(out, b.String())
		}
	}
	return out
}

type mysqlChunk struct {
	text  string
	delim string
}

// mysqlChunks cuts a mysqltest file at `delimiter` directives so each chunk can
// be split with the delimiter that is in force for it.
func mysqlChunks(src string) []mysqlChunk {
	var out []mysqlChunk
	delim := ";"
	start := 0
	for _, ln := range lineSpans(src) {
		next, ok := delimiterDirective(strings.TrimSpace(ln.text), delim)
		if !ok {
			continue
		}
		if ln.start > start {
			out = append(out, mysqlChunk{text: src[start:ln.start], delim: delim})
		}
		delim = next
		start = ln.end
	}
	return append(out, mysqlChunk{text: src[start:], delim: delim})
}

// delimiterDirective parses a `delimiter <new>` line, with or without the `--`
// prefix. mysqltest terminates the directive line with the delimiter still in
// force, so `delimiter ;//` means "back to ;" and `delimiter //;` means "// now".
// The older dotted form (`--delimiter $$` on its own line) has to keep working
// too, so a trailing current delimiter is only stripped when something is left.
func delimiterDirective(line, cur string) (string, bool) {
	rest := ""
	switch {
	case len(line) >= 9 && strings.EqualFold(line[:9], "delimiter") &&
		len(line) > 9 && (line[9] == ' ' || line[9] == '\t'):
		rest = line[9:]
	case strings.HasPrefix(line, "--"):
		body := strings.TrimSpace(line[2:])
		if len(body) <= 9 || !strings.EqualFold(body[:9], "delimiter") ||
			(body[9] != ' ' && body[9] != '\t') {
			return "", false
		}
		rest = body[9:]
	default:
		return "", false
	}

	rest = strings.TrimSpace(rest)
	if rest == "" {
		return "", false
	}
	if i := strings.IndexAny(rest, " \t"); i >= 0 {
		rest = rest[:i]
	}
	if token := rest; token != cur && len(token) > len(cur) && strings.HasSuffix(token, cur) {
		rest = token[:len(token)-len(cur)]
	}
	if rest == "" {
		return "", false
	}
	return rest, true
}

// mysqlDirectiveRe matches the mysqltest statements that are not SQL. Words that
// can also open a SQL statement (SET, IF, END, DO, ...) are deliberately absent:
// mangling a real statement is worse than keeping a stray DSL line, which the
// SQL keyword filter removes anyway.
var mysqlDirectiveRe = regexp.MustCompile(`^(?:` +
	`--|#|` +
	`let\b|eval\b|inc\b|dec\b|source\b|connect\b|disconnect\b|connection\b|` +
	`write_file\b|cat_file\b|remove_file\b|append_file\b|mkdir\b|rmdir\b|chmod\b|` +
	`system\b|exec\b|perl\b|error\b|sleep\b|real_sleep\b|sorted_result\b|` +
	`replace_result\b|replace_column\b|replace_regex\b|result_format\b|` +
	`enable_\w+|disable_\w+|query_\w+|assert\b|skip\b|atomically\b|` +
	`[{}]` +
	`)`)

// mysqlBlockOpeners are the mysqltest DSL words whose block header ends a line
// with `{`. Only those lines are scaffolding: a SQL line that happens to end in
// `{` (a literal wrapped across lines) must survive.
var mysqlBlockOpeners = []string{"if", "else", "elseif", "while", "for"}

func isMySQLBlockOpener(t string) bool {
	if !strings.HasSuffix(t, "{") {
		return false
	}
	word := t
	if i := strings.IndexAny(word, " \t("); i > 0 {
		word = word[:i]
	}
	for _, opener := range mysqlBlockOpeners {
		if strings.EqualFold(word, opener) {
			return true
		}
	}
	return false
}

// stripMySQLDirectives removes mysqltest control lines and block scaffolding,
// keeping the lines in between (which is where the SQL is).
func stripMySQLDirectives(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	for _, ln := range lineSpans(src) {
		t := strings.TrimSpace(ln.text)
		if t == "" {
			b.WriteString("\n")
			continue
		}
		if mysqlDirectiveRe.MatchString(t) || isMySQLBlockOpener(t) {
			b.WriteString("\n")
			continue
		}
		b.WriteString(ln.text)
		b.WriteString("\n")
	}
	return b.String()
}

// lineSpan is a line of src without its trailing newline, plus its offsets.
type lineSpan struct {
	text       string
	start, end int
}

// lineSpans splits src into lines, keeping byte offsets so callers can splice
// the original text. A trailing partial line is included; end points past the
// consumed newline so ranges do not overlap.
func lineSpans(src string) []lineSpan {
	var out []lineSpan
	start := 0
	for i := 0; i < len(src); i++ {
		if src[i] != '\n' {
			continue
		}
		out = append(out, lineSpan{text: src[start:i], start: start, end: i + 1})
		start = i + 1
	}
	if start < len(src) {
		out = append(out, lineSpan{text: src[start:], start: start, end: len(src)})
	}
	return out
}
