package sqlcorpus

import (
	"regexp"
	"strings"
)

// extractStatements turns one upstream file into candidate SQL statements.
// Each suite needs its own pre-pass: PostgreSQL files are psql scripts, SQLite
// tests are TCL with SQL inside braces, and MySQL tests are the mysqltest DSL.
func extractStatements(src string, s Source) []string {
	switch s.Dialect {
	case DialectPostgreSQL:
		return splitStatements(stripCopyData(src), postgresDialect, ";")

	case DialectSQLite:
		var out []string
		for _, block := range sqliteBlocks(src) {
			out = append(out, splitStatements(block, sqliteDialect, ";")...)
		}
		return out

	case DialectMySQL:
		var out []string
		for _, chunk := range mysqlChunks(src) {
			clean := stripMySQLDirectives(chunk.text)
			out = append(out, splitStatements(clean, mysqlDialect, chunk.delim)...)
		}
		return out
	}
	return nil
}

// stripCopyData drops the inline rows of `COPY ... FROM stdin`, which are data,
// not SQL, and would otherwise be scanned as statements.
func stripCopyData(src string) string {
	var b strings.Builder
	b.Grow(len(src))
	skipping := false
	for _, ln := range lineSpans(src) {
		text := ln.text
		if skipping {
			if strings.TrimSpace(text) == `\.` {
				skipping = false
			}
			b.WriteString("\n")
			continue
		}
		b.WriteString(text)
		b.WriteString("\n")
		if isCopyFromStdin(text) {
			skipping = true
		}
	}
	return b.String()
}

func isCopyFromStdin(line string) bool {
	t := strings.ToLower(strings.TrimSpace(line))
	return strings.HasPrefix(t, "copy ") && strings.Contains(t, "stdin")
}

// sqliteBlocks returns the leaf brace blocks of a SQLite TCL test file. Nested
// blocks are descended into, because the SQL sits inside `execsql { ... }`
// inside `do_test ... { ... }` inside `if {...} { ... }`.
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
			inner := src[i+1 : end]
			if strings.ContainsRune(inner, '{') {
				walk(i+1, end)
			} else {
				out = append(out, inner)
			}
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

var mysqlDelimiterRe = regexp.MustCompile(`(?i)^[\t ]*(?:--[\t ]*)?delimiter[\t ]+(\S+)[\t ]*$`)

// mysqlChunks cuts a mysqltest file at `delimiter` directives so each chunk can
// be split with the delimiter that is in force for it.
func mysqlChunks(src string) []mysqlChunk {
	var out []mysqlChunk
	delim := ";"
	start := 0
	for _, ln := range lineSpans(src) {
		m := mysqlDelimiterRe.FindStringSubmatch(strings.TrimSpace(ln.text))
		if m == nil {
			continue
		}
		if ln.start > start {
			out = append(out, mysqlChunk{text: src[start:ln.start], delim: delim})
		}
		if d := strings.Trim(strings.TrimSuffix(m[1], ";"), `"'`); d != "" {
			delim = d
		} else {
			delim = ";"
		}
		start = ln.end
	}
	return append(out, mysqlChunk{text: src[start:], delim: delim})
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
		if mysqlDirectiveRe.MatchString(t) || strings.HasSuffix(t, "{") {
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
