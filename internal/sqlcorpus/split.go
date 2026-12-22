package sqlcorpus

import "strings"

// dialect carries the lexical rules the statement scanner needs. They differ
// enough between engines (dollar quoting, backslash escapes, bracketed
// identifiers) that one permissive scanner silently mangles real test files -
// a BLOB full of apostrophes would swallow the rest of the file.
type dialect struct {
	name             string
	backslashEscapes bool // '...' honours \' (MySQL)
	dollarQuotes     bool // $tag$ ... $tag$ (PostgreSQL)
	brackets         bool // [identifier] (SQLite)
	hashComments     bool // # to end of line (MySQL)
	nestedComments   bool // /* /* */ */ (PostgreSQL)
	psqlMeta         bool // \command to end of line (psql scripts)
	copyData         bool // `COPY ... FROM stdin` is followed by raw data lines
}

var (
	postgresDialect = dialect{
		name:           DialectPostgreSQL,
		dollarQuotes:   true,
		nestedComments: true,
		psqlMeta:       true,
		copyData:       true,
	}
	sqliteDialect = dialect{name: DialectSQLite, brackets: true}
	mysqlDialect  = dialect{name: DialectMySQL, backslashEscapes: true, hashComments: true}
)

// splitStatements lexes src and returns the statements it contains, with
// comments removed and runs of whitespace collapsed outside literals. delim is
// the statement terminator (";" everywhere except MySQL, where mysqltest can
// change it mid-file).
func splitStatements(src string, d dialect, delim string) []string {
	if delim == "" {
		delim = ";"
	}
	var (
		out    []string
		cur    strings.Builder
		lastWS bool
	)

	writeSpace := func() {
		if cur.Len() > 0 && !lastWS {
			cur.WriteByte(' ')
			lastWS = true
		}
	}
	put := func(c byte) {
		cur.WriteByte(c)
		lastWS = false
	}
	putRaw := func(s string) {
		cur.WriteString(s)
		lastWS = false
	}
	flush := func() string {
		s := strings.TrimSpace(cur.String())
		cur.Reset()
		lastWS = false
		if s != "" {
			out = append(out, s)
		}
		return s
	}
	isSpace := func(c byte) bool { return c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '\f' || c == '\v' }

	i := 0
	for i < len(src) {
		c := src[i]

		switch {
		case isSpace(c):
			writeSpace()
			i++

		case c == '\'' || c == '"' || c == '`':
			esc := d.backslashEscapes
			if c == '\'' && !esc && i > 0 && (src[i-1] == 'E' || src[i-1] == 'e') {
				// PostgreSQL E'...' strings honour backslash escapes even
				// though ordinary '...' strings do not.
				esc = i < 2 || !isIdentByte(src[i-2])
			}
			put(c)
			i++
			for i < len(src) {
				ch := src[i]
				if esc && ch == '\\' && i+1 < len(src) {
					putRaw(src[i : i+2])
					i += 2
					continue
				}
				put(ch)
				i++
				if ch == c {
					// A doubled quote is an embedded quote, not a terminator.
					if i < len(src) && src[i] == c {
						put(c)
						i++
						continue
					}
					break
				}
			}

		case c == '[' && d.brackets:
			put(c)
			i++
			for i < len(src) {
				ch := src[i]
				put(ch)
				i++
				if ch == ']' {
					break
				}
			}

		case c == '$' && d.dollarQuotes:
			tag, n := dollarTag(src[i:])
			if n == 0 {
				put(c)
				i++
				continue
			}
			putRaw(tag)
			i += n
			if end := strings.Index(src[i:], tag); end >= 0 {
				putRaw(src[i : i+end+len(tag)])
				i += end + len(tag)
			} else {
				putRaw(src[i:])
				i = len(src)
			}

		case c == '-' && i+1 < len(src) && src[i+1] == '-':
			for i < len(src) && src[i] != '\n' {
				i++
			}
			writeSpace()

		case c == '#' && d.hashComments:
			for i < len(src) && src[i] != '\n' {
				i++
			}
			writeSpace()

		case c == '/' && i+1 < len(src) && src[i+1] == '*':
			depth := 1
			i += 2
			for i < len(src) && depth > 0 {
				if src[i] == '*' && i+1 < len(src) && src[i+1] == '/' {
					depth--
					i += 2
					continue
				}
				if d.nestedComments && src[i] == '/' && i+1 < len(src) && src[i+1] == '*' {
					depth++
					i += 2
					continue
				}
				i++
			}
			writeSpace()

		case c == '\\' && d.psqlMeta:
			// \gset, \gexec, \copy, \set ...: psql consumes the rest of the line.
			for i < len(src) && src[i] != '\n' {
				i++
			}
			writeSpace()

		case strings.HasPrefix(src[i:], delim):
			stmt := flush()
			i += len(delim)
			// A psql COPY payload is data, not SQL: jump over it here, at the
			// top level, so a dollar-quoted body that mentions COPY is safe.
			if d.copyData && isCopyFromStdin(stmt) {
				i = skipCopyData(src, i)
			}

		default:
			// A lone '}' or ')' left over from the surrounding test harness ends
			// up glued to the previous statement; trimming below removes it.
			put(c)
			i++
		}
	}
	flush()

	trimmed := out[:0]
	for _, s := range out {
		s = strings.TrimSpace(strings.Trim(s, ";"))
		if d.psqlMeta && hasPsqlVariable(s) {
			continue
		}
		if isSQLStatement(s, d) {
			trimmed = append(trimmed, s)
		}
	}
	return trimmed
}

// hasPsqlVariable reports psql's `:'name'` interpolation, which is not SQL: a
// psql script uses it for file names (`COPY t FROM :'file'`) and no engine (or
// future parser) can execute the statement as written. The quoted form is used
// so a slice expression like `arr[1:2]` is not caught.
func hasPsqlVariable(s string) bool {
	inQuote := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if inQuote && i+1 < len(s) && s[i+1] == '\'' {
				i++
				continue
			}
			inQuote = !inQuote
		case ':':
			if !inQuote && i+1 < len(s) && s[i+1] == '\'' {
				return true
			}
		}
	}
	return false
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// dollarTag reports the dollar-quote tag at the start of s ($tag$) and its
// length, or (_, 0) when s is not a dollar quote. Positional parameters ($1)
// are not tags.
func dollarTag(s string) (string, int) {
	if s == "" || s[0] != '$' {
		return "", 0
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if c == '$' {
			return s[:i+1], i + 1
		}
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || i > 1 && c >= '0' && c <= '9') {
			return "", 0
		}
	}
	return "", 0
}

// sqlKeywords are the statement-initial words worth keeping. Everything else is
// TCL, mysqltest DSL, psql noise or expected-output text.
var sqlKeywords = map[string]bool{
	"SELECT": true, "WITH": true, "VALUES": true, "TABLE": true,
	"INSERT": true, "REPLACE": true, "UPDATE": true, "DELETE": true, "MERGE": true, "UPSERT": true,
	"CREATE": true, "ALTER": true, "DROP": true, "TRUNCATE": true, "RENAME": true, "COMMENT": true,
	"GRANT": true, "REVOKE": true, "ANALYZE": true, "VACUUM": true, "REINDEX": true, "EXPLAIN": true,
	"BEGIN": true, "START": true, "COMMIT": true, "END": true, "ROLLBACK": true,
	"SAVEPOINT": true, "RELEASE": true, "SET": true, "SHOW": true, "USE": true,
	"DECLARE": true, "PREPARE": true, "EXECUTE": true, "DEALLOCATE": true, "CALL": true, "DO": true,
	"COPY": true, "PRAGMA": true, "ATTACH": true, "DETACH": true, "LOCK": true, "UNLOCK": true,
	"REFRESH": true, "CHECK": true, "OPTIMIZE": true, "FLUSH": true, "RESET": true, "KILL": true,
	"LISTEN": true, "NOTIFY": true, "SECURITY": true, "IMPORT": true, "LOAD": true, "HANDLER": true,
}

// sqliteExcluded lists keywords that are SQL elsewhere but are TCL commands far
// more often than SQL inside a SQLite test file.
var sqliteExcluded = map[string]bool{"SET": true, "DO": true, "LOAD": true, "IMPORT": true}

// isSQLStatement reports whether s opens with a statement keyword. Parenthesised
// set-operation branches are unwrapped first.
func isSQLStatement(s string, d dialect) bool {
	s = strings.TrimSpace(s)
	for strings.HasPrefix(s, "(") {
		s = strings.TrimSpace(s[1:])
	}
	if len(s) < 6 {
		return false
	}
	end := 0
	for end < len(s) && isIdentByte(s[end]) {
		end++
	}
	word := strings.ToUpper(s[:end])
	if d.name == DialectSQLite && sqliteExcluded[word] {
		return false
	}
	return sqlKeywords[word]
}
