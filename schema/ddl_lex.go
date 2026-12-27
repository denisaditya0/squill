package schema

import (
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

type ddlTokenKind int

const (
	ddlTokEOF    ddlTokenKind = iota
	ddlTokWord                // unquoted identifier or keyword
	ddlTokIdent               // quoted identifier, text unescaped
	ddlTokString              // '...' literal, text unescaped
	ddlTokNumber
	ddlTokPunct
)

type ddlToken struct {
	kind  ddlTokenKind
	text  string
	start int // byte offset of the first byte
	end   int // byte offset just past the last byte
	line  int
	col   int
}

func (t ddlToken) describe() string {
	switch t.kind {
	case ddlTokEOF:
		return "end of input"
	case ddlTokWord:
		return fmt.Sprintf("%q", t.text)
	case ddlTokIdent:
		return fmt.Sprintf("quoted identifier %q", t.text)
	case ddlTokString:
		return "string literal"
	case ddlTokNumber:
		return "number " + t.text
	default:
		return fmt.Sprintf("%q", t.text)
	}
}

// lexDDL splits DDL text into tokens, skipping SQL comments. Strings and
// quoted identifiers support doubled-quote escapes only: backslash is never
// an escape character (standard_conforming_strings), matching docs/security.md.
func lexDDL(src []byte) ([]ddlToken, error) {
	toks := make([]ddlToken, 0, len(src)/4+8)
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
	emit := func(kind ddlTokenKind, text string, start, sl, sc int) {
		toks = append(toks, ddlToken{kind: kind, text: text, start: start, end: i, line: sl, col: sc})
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
						b.WriteByte('\'')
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
			emit(ddlTokString, b.String(), start, sl, sc)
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
			emit(ddlTokIdent, b.String(), start, sl, sc)
		case unicode.IsDigit(r):
			sl, sc, start := line, col, i
			step()
			for i < len(src) && (unicode.IsDigit(peek()) || peek() == '.') {
				step()
			}
			emit(ddlTokNumber, string(src[start:i]), start, sl, sc)
		case isIdentStart(r):
			sl, sc, start := line, col, i
			for i < len(src) && isIdentPart(peek()) {
				step()
			}
			emit(ddlTokWord, string(src[start:i]), start, sl, sc)
		default:
			sl, sc, start := line, col, i
			step()
			emit(ddlTokPunct, string(src[start:i]), start, sl, sc)
		}
	}
	toks = append(toks, ddlToken{kind: ddlTokEOF, start: len(src), end: len(src), line: line, col: col})
	return toks, nil
}

func isIdentStart(r rune) bool {
	return r == '_' || r == '$' || unicode.IsLetter(r)
}

func isIdentPart(r rune) bool {
	return isIdentStart(r) || unicode.IsDigit(r)
}
