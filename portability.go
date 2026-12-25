package squill

import (
	"errors"
	"fmt"
	"strings"
)

// PortabilityIssueKind classifies one finding from CheckPortability.
type PortabilityIssueKind int

const (
	// PortabilityIssueUnsupportedFeature: the target dialect has no native or
	// emulated cell for a SQL feature the statement uses (*UnsupportedError).
	PortabilityIssueUnsupportedFeature PortabilityIssueKind = iota
	// PortabilityIssueUnsupportedFunction: a matrix-resolved semantic function
	// has no usable cell for the target (*UnsupportedFunctionError).
	PortabilityIssueUnsupportedFunction
	// PortabilityIssueDialectMismatch: a dialect-owned helper or nested
	// statement from another factory cannot render for the target
	// (*DialectMismatchError).
	PortabilityIssueDialectMismatch
	// PortabilityIssueUnknownFunction: Func[T] calls a function outside the
	// matrix, so its portability is caller-owned (non-blocking finding).
	PortabilityIssueUnknownFunction
	// PortabilityIssueUnknownRawSQL: Raw, RawValue, RawSQL or a raw string
	// expression contains SQL text whose portability is unknown (non-blocking).
	PortabilityIssueUnknownRawSQL
	// PortabilityIssueExternalStatement: the Statement does not expose its
	// source dialect (external implementation), so it cannot be retargeted.
	PortabilityIssueExternalStatement
	// PortabilityIssueRenderError: any other render failure (invalid builder,
	// parameter budget, zero value, nil target, ...).
	PortabilityIssueRenderError
)

func (k PortabilityIssueKind) String() string {
	switch k {
	case PortabilityIssueUnsupportedFeature:
		return "unsupported feature"
	case PortabilityIssueUnsupportedFunction:
		return "unsupported function"
	case PortabilityIssueDialectMismatch:
		return "dialect mismatch"
	case PortabilityIssueUnknownFunction:
		return "unknown function"
	case PortabilityIssueUnknownRawSQL:
		return "unknown raw SQL"
	case PortabilityIssueExternalStatement:
		return "external statement"
	case PortabilityIssueRenderError:
		return "render error"
	default:
		return "unknown issue"
	}
}

// PortabilityIssue is one finding from CheckPortability. Err is set only on
// blocking findings (accidents that prevented SQL from being rendered); non-
// blocking findings (unknown Func/raw SQL) leave Err nil and report SQL.
//
// String output never includes bound argument values or raw SQL bodies.
type PortabilityIssue struct {
	Kind      PortabilityIssueKind
	Function  Function // set for function findings
	Name      string   // feature, function, raw label, helper or statement type
	Reason    string
	Alternate string // gap-register hint; never applied automatically
	Source    string
	Target    string
	Err       error
}

// Blocking reports whether this finding prevented SQL rendering.
func (i PortabilityIssue) Blocking() bool { return i.Err != nil }

func (i PortabilityIssue) String() string {
	var b strings.Builder
	b.WriteString(i.Kind.String())
	subject := i.Name
	if i.Function != "" {
		subject = string(i.Function)
	}
	if subject != "" {
		b.WriteByte(' ')
		b.WriteString(subject)
	}
	if i.Source != "" || i.Target != "" {
		b.WriteString(" [")
		b.WriteString(i.Source)
		b.WriteString(" -> ")
		b.WriteString(i.Target)
		b.WriteByte(']')
	}
	if i.Reason != "" {
		b.WriteString(": ")
		b.WriteString(i.Reason)
	}
	if i.Alternate != "" {
		b.WriteString(" (alternate: ")
		b.WriteString(i.Alternate)
		b.WriteString(")")
	}
	return b.String()
}

// PortabilityReport is the result of checking whether stmt renders for a
// target dialect. Source is the dialect the statement was built with, Target
// the dialect checked against. SQL and Args are the rendered target statement
// in ToSQL form when nothing blocked; they are empty when Blocked reports true.
// Issues is deterministic: the blocking issue (if any) comes first, followed
// by non-blocking findings in first-seen render order, deduplicated by kind
// and subject.
type PortabilityReport struct {
	Source Dialect
	Target Dialect
	SQL    string
	Args   []any
	Issues []PortabilityIssue
}

// Blocked reports whether rendering failed for the target dialect. Any
// blocking issue (including an external statement or a render error) makes
// the report blocked.
func (r PortabilityReport) Blocked() bool {
	for _, is := range r.Issues {
		if is.Blocking() {
			return true
		}
	}
	return false
}

// Portable reports whether the statement is fully portable to the target:
// it rendered without blocking and no unknown-function or unknown-raw-SQL
// findings remain. A statement with only non-blocking findings renders
// (Blocked is false) but is not Portable because its portability is unknown.
func (r PortabilityReport) Portable() bool {
	return !r.Blocked() && len(r.Issues) == 0
}

// String renders a human-readable report: one header line with source ->
// target and status, then one indented line per issue. It never prints bound
// argument values or raw SQL bodies.
func (r PortabilityReport) String() string {
	var b strings.Builder
	b.WriteString("squill portability ")
	b.WriteString(dialectDisplayName(r.Source))
	b.WriteString(" -> ")
	b.WriteString(dialectDisplayName(r.Target))
	switch {
	case r.Blocked():
		fmt.Fprintf(&b, ": blocked (%d issue(s))", len(r.Issues))
	case len(r.Issues) > 0:
		fmt.Fprintf(&b, ": not portable (%d issue(s))", len(r.Issues))
	default:
		b.WriteString(": portable")
	}
	for _, is := range r.Issues {
		b.WriteString("\n  - ")
		b.WriteString(is.String())
	}
	return b.String()
}

// CheckPortability renders stmt for target without sending SQL anywhere and
// reports whether the retarget is safe. Blocking capabilities fail closed and
// are classified (unsupported feature/function, dialect mismatch, external
// statement, render error); Func calls and user raw SQL render but are
// reported as non-blocking unknown-portability findings. Bound argument values
// and raw SQL bodies never appear in issues or String output.
//
// It uses the same renderer as RenderTo; a report with Blocked()==false has
// SQL and Args matching RenderTo's output, and Portable() adds the guarantee
// that no unknown-portability escape hatches were used.
func CheckPortability(target Dialect, stmt Statement) PortabilityReport {
	to := dialectDisplayName(target)
	if target == nil {
		return PortabilityReport{
			Target: nil,
			Issues: []PortabilityIssue{{
				Kind:   PortabilityIssueRenderError,
				Name:   "target dialect",
				Reason: "nil target dialect",
				Source: "nil",
				Target: to,
				Err:    errors.New("squill: CheckPortability: nil target dialect"),
			}},
		}
	}
	if stmt == nil {
		return PortabilityReport{
			Target: target,
			Issues: []PortabilityIssue{{
				Kind:   PortabilityIssueRenderError,
				Name:   "statement",
				Reason: "nil statement",
				Source: "nil",
				Target: to,
				Err:    errors.New("squill: CheckPortability: nil statement"),
			}},
		}
	}
	rep := PortabilityReport{Target: target}
	sd, ok := stmt.(sourceDialecter)
	if !ok {
		rep.Issues = []PortabilityIssue{externalStatementIssue(stmt, "nil", to)}
		return rep
	}
	src := sd.sourceDialect()
	rep.Source = src
	from := dialectDisplayName(src)
	if src == nil {
		rep.Issues = []PortabilityIssue{{
			Kind:   PortabilityIssueRenderError,
			Name:   "source dialect",
			Reason: "builder has no source dialect (zero value); construct it from a DB factory",
			Source: from,
			Target: to,
			Err:    errNoDialect,
		}}
		return rep
	}
	n, ok := stmt.(Expr)
	if !ok {
		rep.Issues = []PortabilityIssue{externalStatementIssue(stmt, from, to)}
		return rep
	}
	col := newPortabilityCollector(src, target)
	sqlText, args, err := renderDialect(target, src, col, n)
	if err != nil {
		blocking := classifyRenderError(err, from, to)
		// Blocking first, then collected non-blocking findings in render order.
		issues := make([]PortabilityIssue, 0, 1+len(col.issues))
		issues = append(issues, blocking)
		issues = append(issues, col.issues...)
		rep.Issues = issues
		return rep
	}
	rep.SQL = sqlText
	rep.Args = args
	rep.Issues = col.issues
	return rep
}

func externalStatementIssue(stmt Statement, from, to string) PortabilityIssue {
	return PortabilityIssue{
		Kind:   PortabilityIssueExternalStatement,
		Name:   fmt.Sprintf("%T", stmt),
		Reason: "statement type does not expose its source dialect; it cannot be retargeted or checked",
		Source: from,
		Target: to,
		Err:    &externalStatementError{stmt: stmt},
	}
}

func classifyRenderError(err error, from, to string) PortabilityIssue {
	base := PortabilityIssue{Source: from, Target: to, Err: err}
	var ufe *UnsupportedFunctionError
	if errors.As(err, &ufe) {
		base.Kind = PortabilityIssueUnsupportedFunction
		base.Function = ufe.Function
		base.Name = string(ufe.Function)
		base.Reason = ufe.Reason
		if base.Reason == "" {
			base.Reason = "not supported by dialect " + ufe.Dialect
		}
		base.Alternate = ufe.Alternate
		return base
	}
	var ue *UnsupportedError
	if errors.As(err, &ue) {
		base.Kind = PortabilityIssueUnsupportedFeature
		base.Name = string(ue.Feature)
		base.Reason = fmt.Sprintf("feature %s is not supported by dialect %s", ue.Feature, ue.Dialect)
		return base
	}
	var dme *DialectMismatchError
	if errors.As(err, &dme) {
		base.Kind = PortabilityIssueDialectMismatch
		base.Name = dme.Helper
		base.Reason = fmt.Sprintf("%s belongs to dialect %s and cannot render for %s", dme.Helper, dme.Owner, dme.Dialect)
		return base
	}
	base.Kind = PortabilityIssueRenderError
	base.Reason = "statement could not be rendered for the target dialect"
	return base
}

type portabilityKey struct {
	kind PortabilityIssueKind
	key  string
}

type portabilityCollector struct {
	source string
	target string
	issues []PortabilityIssue
	seen   map[portabilityKey]struct{}
}

func newPortabilityCollector(source, target Dialect) *portabilityCollector {
	return &portabilityCollector{
		source: dialectDisplayName(source),
		target: dialectDisplayName(target),
		seen:   make(map[portabilityKey]struct{}, 4),
	}
}

func (p *portabilityCollector) add(is PortabilityIssue) {
	if is.Source == "" {
		is.Source = p.source
	}
	if is.Target == "" {
		is.Target = p.target
	}
	key := is.Name
	if is.Function != "" {
		key = string(is.Function)
	}
	k := portabilityKey{kind: is.Kind, key: key}
	if _, ok := p.seen[k]; ok {
		return
	}
	p.seen[k] = struct{}{}
	p.issues = append(p.issues, is)
}

// noteUnknownFunction records a Func[T] call when a portability check is
// rendering (c.report != nil); ordinary ToSQL renders pay nothing.
func (c *ctx) noteUnknownFunction(name string) {
	if c.report == nil {
		return
	}
	c.report.add(PortabilityIssue{
		Kind:   PortabilityIssueUnknownFunction,
		Name:   name,
		Reason: "Func is a global call outside the function matrix; the target database must support it",
	})
}

// noteRaw records user-authored raw SQL (Raw, RawValue, RawSQL, raw string
// expressions) when a portability check is rendering.
func (c *ctx) noteRaw(label string) {
	if c.report == nil {
		return
	}
	if label == "" {
		label = "raw SQL"
	}
	c.report.add(PortabilityIssue{
		Kind:   PortabilityIssueUnknownRawSQL,
		Name:   label,
		Reason: "raw SQL has unknown cross-dialect portability",
	})
}
