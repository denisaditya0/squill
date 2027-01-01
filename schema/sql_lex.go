package schema

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// sqlTokenKind classifies lexer output for statement parsing.
type sqlTokenKind int

const (
	sqlTokEOF    sqlTokenKind = iota
	sqlTokWord                // unquoted identifier or keyword
	sqlTokIdent               // quoted identifier, text unescaped
	sqlTokString              // '...' literal, text unescaped
	sqlTokNumber
	sqlTokParam // $1 or ? - a bind parameter, never SQL text
	sqlTokPunct
)

// sqlToken is one lexer output with source position. Errors carry the
// position, never a value from outside the documented subset.
type sqlToken struct {
	kind sqlTokenKind
	text string
	pos  int // byte offset of the token start
	line int // 1-based line
	col  int // 1-based column
}

func (t sqlToken) describe() string {
	switch t.kind {
	case sqlTokEOF:
		return "end of input"
	case sqlTokWord:
		return fmt.Sprintf("%q", t.text)
	case sqlTokIdent:
		return fmt.Sprintf("quoted identifier %q", t.text)
	case sqlTokString:
		return "string literal"
	case sqlTokParam:
		return "bind parameter"
	case sqlTokNumber:
		return "number " + t.text
	default:
		return fmt.Sprintf("%q", t.text)
	}
}

// lexSQL splits SQL text into tokens, skipping SQL comments. Strings and
// quoted identifiers support doubled-quote escapes only: backslash is never
// an escape character (standard_conforming_strings), matching docs/security.md.
func lexSQL(src []byte) ([]sqlToken, error) {
	toks := make([]sqlToken, 0, len(src)/4+8)
	i, line, col := 0, 1, 1

	peek := func() rune {
		if i >= len(src) {
			return -1
		}
		r, _ := utf8.DecodeRune(src[i:])
		return r
	}
	step := func() {
		r, size := utf8.DecodeRune(src[i:])
		i += size
		if r == '\n' {
			line++
			col = 1
		} else {
			col++
		}
	}
	emit := func(kind sqlTokenKind, text string, start, sl, sc int) {
		toks = append(toks, sqlToken{kind: kind, text: text, pos: start, line: sl, col: sc})
	}

	for i < len(src) {
		r := peek()
		switch {
		case r == ' ' || r == '\t' || r == '\r' || r == '\n':
			step()
		case r == '-' && i+1 < len(src) && src[i+1] == '-':
			for i < len(src) && peek() != '\n' {
				step()
			}
		case r == '/' && i+1 < len(src) && src[i+1] == '*':
			sl, sc := line, col
			depth := 0
			for i < len(src) {
				if src[i] == '/' && i+1 < len(src) && src[i+1] == '*' {
					depth++
					step()
					step()
					continue
				}
				if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
					depth--
					step()
					step()
					if depth == 0 {
						break
					}
					continue
				}
				step()
			}
			if depth != 0 {
				return nil, fmt.Errorf("%d:%d: unterminated block comment", sl, sc)
			}
		case r == '\'':
			sl, sc, start := line, col, i
			step()
			var b strings.Builder
			closed := false
			for i < len(src) {
				if peek() == '\'' {
					step()
					if i < len(src) && peek() == '\'' {
						b.WriteRune('\'')
						step()
						continue
					}
					closed = true
					break
				}
				b.WriteRune(peek())
				step()
			}
			if !closed {
				return nil, fmt.Errorf("%d:%d: unterminated string literal", sl, sc)
			}
			emit(sqlTokString, b.String(), start, sl, sc)
		case r == '"' || r == '`':
			quote := r
			sl, sc, start := line, col, i
			step()
			var b strings.Builder
			closed := false
			for i < len(src) {
				if peek() == quote {
					step()
					if i < len(src) && peek() == quote {
						b.WriteRune(quote)
						step()
						continue
					}
					closed = true
					break
				}
				b.WriteRune(peek())
				step()
			}
			if !closed {
				return nil, fmt.Errorf("%d:%d: unterminated quoted identifier", sl, sc)
			}
			emit(sqlTokIdent, b.String(), start, sl, sc)
		case r == '$':
			// $1 ... $N bind parameters. Anything else is a punct.
			sl, sc, start := line, col, i
			step()
			j := i
			for j < len(src) && unicode.IsDigit(rune(src[j])) {
				j++
			}
			if j == i {
				emit(sqlTokPunct, "$", start, sl, sc)
				continue
			}
			emit(sqlTokParam, string(src[start:j]), start, sl, sc)
			i = j
			continue
		case r == '?':
			sl, sc, start := line, col, i
			step()
			emit(sqlTokParam, "?", start, sl, sc)
		case unicode.IsDigit(r):
			sl, sc, start := line, col, i
			step()
			for i < len(src) && (unicode.IsDigit(peek()) || peek() == '.') {
				step()
			}
			emit(sqlTokNumber, string(src[start:i]), start, sl, sc)
		case sqlIdentStart(r):
			sl, sc, start := line, col, i
			for i < len(src) && sqlIdentPart(peek()) {
				step()
			}
			emit(sqlTokWord, string(src[start:i]), start, sl, sc)
		default:
			sl, sc, start := line, col, i
			step()
			emit(sqlTokPunct, string(src[start:i]), start, sl, sc)
		}
	}
	toks = append(toks, sqlToken{kind: sqlTokEOF, pos: len(src), line: line, col: col})
	return toks, nil
}

func sqlIdentStart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func sqlIdentPart(r rune) bool {
	return sqlIdentStart(r) || unicode.IsDigit(r)
}
