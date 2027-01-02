package sqimport

import (
	"fmt"
	"sort"
	"strings"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/schema"
)

// Advice is one portability finding for an imported statement. It never
// rewrites SQL: Action is a human hint only.
type Advice struct {
	Line    int
	Col     int
	Feature string // squill Feature name ("DISTINCT ON", ...) or ""
	Level   string // "unsupported" / "emulated" / "native" / ""
	Kind    string // "parse" / "feature" / "function" / "raw" / "error"
	Message string // includes Reason/Alternate from the capability cell; never values
}

// Blocking reports whether this finding prevented the statement from being
// rendered for the target dialect.
func (a Advice) Blocking() bool { return a.Kind == "parse" || a.Kind == "error" }

// String renders one line; safe for logs and reports.
func (a Advice) String() string {
	at := ""
	if a.Line > 0 {
		at = fmt.Sprintf("%d:%d: ", a.Line, a.Col)
	}
	return at + a.Message
}

// Advisories carries the full result for one statement.
type Advisories struct {
	Statement string // the normalized source statement (no bound values)
	Target    string // dialect name checked against
	Portable  bool   // rendered clean with no findings
	Blocked   bool   // could not render at all
	Findings  []Advice
}

// Advise parses src, builds it for the target dialect and reports portability
// findings driven by the capability manifest (features.go cells plus the
// function matrix). Unsupported constructs fail closed in Findings, never a
// silent transpile; no alternate is ever applied automatically.
func Advise(d SQLDialect, src []byte) (*Advisories, error) {
	rep := &Advisories{Target: dialectName(d)}

	stmt, err := schema.ParseSQL(src)
	if err != nil {
		line, col := parseErrPos(err)
		rep.Blocked = true
		rep.Findings = append(rep.Findings, Advice{
			Line: line, Col: col, Kind: "parse",
			Message: err.Error(),
		})
		return rep, nil
	}
	rep.Statement = normalize(src)

	// Feature-level scan straight off the AST: distinct-on, locking, set ops.
	rep.Findings = append(rep.Findings, scanFeatures(d, stmt)...)

	// Render through the builder for the target dialect; CheckPortability
	// classifies render errors (unsupported feature/function, dialect
	// mismatch) and unknown Func/raw findings.
	q, err := Import(d, stmt)
	if err != nil {
		rep.Blocked = true
		rep.Findings = append(rep.Findings, Advice{Kind: "error", Message: err.Error()})
		return rep, nil
	}
	dl := dbFor(d).Dialect()
	pr := squill.CheckPortability(dl, q)
	if pr.Blocked() {
		rep.Blocked = true
	}
	for _, is := range pr.Issues {
		rep.Findings = append(rep.Findings, Advice{
			Kind:    issueKind(is.Kind),
			Feature: string(is.Name),
			Level:   issueLevel(is.Kind),
			Message: is.String(),
		})
	}
	rep.Portable = pr.Portable() && len(rep.Findings) == 0
	return rep, nil
}

// parseErrPos extracts the 1-based line/col from a parser error carrying a
// "line:col: " prefix; 0,0 when the prefix is absent.
func parseErrPos(err error) (int, int) {
	var line, col int
	if _, scanErr := fmt.Sscanf(err.Error(), "%d:%d:", &line, &col); scanErr != nil {
		return 0, 0
	}
	return line, col
}

// AdviseAll splits a script into statements and advises each one in order.
func AdviseAll(d SQLDialect, src []byte) ([]*Advisories, error) {
	stmts := splitStatements(src)
	out := make([]*Advisories, 0, len(stmts))
	for _, s := range stmts {
		a, err := Advise(d, s)
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// Summary renders all advisories as a deterministic report; empty when clean.
func Summary(all []*Advisories) string {
	var b strings.Builder
	for _, a := range all {
		if a.Portable && len(a.Findings) == 0 {
			continue
		}
		status := "portable-with-findings"
		if a.Blocked {
			status = "blocked"
		}
		fmt.Fprintf(&b, "statement %q [%s -> %s]:\n", a.Statement, "-", a.Target)
		fmt.Fprintf(&b, "  status: %s\n", status)
		for _, f := range a.Findings {
			fmt.Fprintf(&b, "  - %s\n", f.String())
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

// dbFor returns the factory bound to d (shared with the builder).
func dbFor(d SQLDialect) *squill.DB {
	b := &builder{d: d}
	return b.db()
}

// scanFeatures checks capability cells directly on the parsed AST.
func scanFeatures(d SQLDialect, stmt schema.SQLStmt) []Advice {
	var out []Advice
	dl := dbFor(d).Dialect()
	check := func(f squill.Feature, what string) {
		switch dl.Support(f) {
		case squill.SupportNone:
			out = append(out, Advice{
				Feature: string(f), Level: "unsupported", Kind: "feature",
				Message: fmt.Sprintf("%s: %s is not supported by %s; rewrite by hand (never auto-substituted)", what, f, dl.Name()),
			})
		case squill.SupportEmulated:
			out = append(out, Advice{
				Feature: string(f), Level: "emulated", Kind: "feature",
				Message: fmt.Sprintf("%s: %s is emulated on %s; rendering rewrites it deterministically", what, f, dl.Name()),
			})
		}
	}
	scan := func(s *schema.SelectStmt) {
		if s.Distinct || len(s.DistinctOn) > 0 {
			check(squill.FeatureDistinctOn, "DISTINCT ON")
		}
		if s.Locking != "" {
			if s.Locking == "FOR SHARE" {
				check(squill.FeatureForShare, "locking clause")
			} else {
				check(squill.FeatureForUpdate, "locking clause")
			}
		}
		if s.LockingWait == "SKIP LOCKED" {
			check(squill.FeatureSkipLocked, "locking wait")
		}
		if s.Offset != nil && s.Limit == nil {
			check(squill.FeatureOffsetOnly, "OFFSET without LIMIT")
		}
	}
	// Only the top-level statement plus CTE bodies; subqueries already fail
	// closed at render time through the same cells.
	switch st := stmt.(type) {
	case *schema.SelectStmt:
		scan(st)
	}
	return out
}

func issueKind(k squill.PortabilityIssueKind) string {
	switch k {
	case squill.PortabilityIssueUnsupportedFeature:
		return "feature"
	case squill.PortabilityIssueUnsupportedFunction:
		return "function"
	case squill.PortabilityIssueDialectMismatch:
		return "error"
	case squill.PortabilityIssueUnknownFunction:
		return "function"
	case squill.PortabilityIssueUnknownRawSQL:
		return "raw"
	case squill.PortabilityIssueExternalStatement, squill.PortabilityIssueRenderError:
		return "error"
	}
	return "error"
}

func issueLevel(k squill.PortabilityIssueKind) string {
	if k == squill.PortabilityIssueUnsupportedFeature {
		return "unsupported"
	}
	return ""
}

func dialectName(d SQLDialect) string {
	switch d {
	case MySQL:
		return "mysql"
	case SQLite:
		return "sqlite"
	case Oracle12:
		return "oracle (12c+)"
	case Oracle11:
		return "oracle (11g)"
	}
	return "postgresql"
}

// splitStatements splits a script on top-level semicolons (quotes/comments are
// already handled by the tokenizer level rules used by the lexer).
func splitStatements(src []byte) [][]byte {
	var out [][]byte
	start := 0
	for i := 0; i < len(src); i++ {
		switch src[i] {
		case '\'':
			for i++; i < len(src) && src[i] != '\''; i++ {
				if src[i] == '\'' && i+1 < len(src) && src[i+1] == '\'' {
					i++
				}
			}
		case '-':
			if i+1 < len(src) && src[i+1] == '-' {
				for i < len(src) && src[i] != '\n' {
					i++
				}
			}
		case ';':
			stmt := trimSpaceBytes(src[start:i])
			if len(stmt) > 0 {
				out = append(out, stmt)
			}
			start = i + 1
		}
	}
	if stmt := trimSpaceBytes(src[start:]); len(stmt) > 0 {
		out = append(out, stmt)
	}
	return out
}

func trimSpaceBytes(b []byte) []byte {
	for len(b) > 0 && (b[0] == ' ' || b[0] == '\t' || b[0] == '\n' || b[0] == '\r') {
		b = b[1:]
	}
	for len(b) > 0 && (b[len(b)-1] == ' ' || b[len(b)-1] == '\t' || b[len(b)-1] == '\n' || b[len(b)-1] == '\r') {
		b = b[:len(b)-1]
	}
	return b
}

// normalize collapses runs of whitespace for the report statement text.
func normalize(src []byte) string {
	return string(trimSpaceBytes(src))
}

// sortedFindings orders findings deterministically (line, col, message).
func sortedFindings(f []Advice) []Advice {
	out := append([]Advice(nil), f...)
	sort.Slice(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Col != out[j].Col {
			return out[i].Col < out[j].Col
		}
		return out[i].Message < out[j].Message
	})
	return out
}
