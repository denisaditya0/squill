package squill

import (
	"errors"
	"fmt"
	"sort"
	"strings"
)

// DialectBuilder assembles a custom Dialect from data and pure functions,
// without editing features.go or the built-in dialect table. Build validates
// the configuration (complete feature cells, quote/placeholder/pagination,
// type mappings) so a missing cell can never be mistaken for native support.
//
//	d, err := squill.NewDialect("mssql").
//	    Quote(func(s string) string { return "[" + strings.ReplaceAll(s, "]", "]]") + "]" }).
//	    Placeholder(func(n int) string { return fmt.Sprintf("@p%d", n) }).
//	    Pagination(func(stmt string, limit, offset *uint64) (string, error) { ... }).
//	    Features(features).Types(types).Build()
//
// Optional setters expose the same capability hooks the built-in dialects use;
// anything left unset fails closed with *UnsupportedError.
type DialectBuilder struct {
	d       *dialect
	err     error
	derived bool
}

// NewDialect starts a custom dialect builder.
func NewDialect(name string) *DialectBuilder {
	name = strings.TrimSpace(name)
	if name == "" {
		return &DialectBuilder{d: &dialect{}, err: errors.New("squill: custom dialect requires a name")}
	}
	return &DialectBuilder{d: &dialect{name: name}}
}

// DeriveDialect starts a builder for an extended copy of base. The copied
// dialect inherits base's quoting, placeholder, pagination, features, types,
// built-in function cells for its built-in owning family and every optional
// capability hook (ties pagination, param budgets, regex style,
// null-safe equality, DROP INDEX ... ON table, literal posture). Any
// DialectBuilder setter can be applied to the copy, not only Functions.
// The base dialect is never mutated. Deriving from an already-derived
// dialect is rejected; declare all cells in one Functions map.
//
// A derived dialect keeps the base's built-in family for existing owned helpers
// (pg.*, mysql.*, sqlite.*, oracle.*) but gets its own instance identity for
// user-owned helpers. Build two derived instances separately instead of
// chaining DeriveDialect calls.
func DeriveDialect(base Dialect) *DialectBuilder {
	if base == nil {
		return &DialectBuilder{d: &dialect{}, err: errors.New("squill: DeriveDialect requires a base dialect")}
	}
	x, ok := base.(*dialect)
	if !ok || x == nil {
		return &DialectBuilder{d: &dialect{}, err: fmt.Errorf("squill: DeriveDialect requires a built-in or NewDialect dialect, got %T", base)}
	}
	if x.derivedFrom != nil {
		return &DialectBuilder{d: &dialect{}, err: fmt.Errorf("squill: cannot derive from already-derived dialect %s; declare all cells in one DeriveDialect(...).Functions(...) call", x.name)}
	}
	nd := *x
	nd.derivedFrom = x
	nd.functionCells = nil
	nd.row = nil
	features := make(map[Feature]SupportLevel, len(AllFeatures))
	for _, f := range AllFeatures {
		features[f] = x.Support(f)
	}
	nd.features = features
	if x.typeMap != nil {
		types := make(map[typeKind]string, len(x.typeMap))
		for k, v := range x.typeMap {
			types[k] = v
		}
		nd.typeMap = types
	}
	return &DialectBuilder{d: &nd, derived: true}
}

func (b *DialectBuilder) fail(err error) *DialectBuilder {
	if b.err == nil {
		b.err = err
	}
	return b
}

func (b *DialectBuilder) label() string {
	if b.derived {
		return "derived dialect"
	}
	return "custom dialect"
}

// Quote sets identifier quoting (required).
func (b *DialectBuilder) Quote(fn func(string) string) *DialectBuilder {
	if fn == nil {
		return b.fail(fmt.Errorf("squill: %s Quote function is nil", b.label()))
	}
	b.d.quote = fn
	return b
}

// Placeholder sets the bind marker for the n-th argument (required, 1-based).
func (b *DialectBuilder) Placeholder(fn func(int) string) *DialectBuilder {
	if fn == nil {
		return b.fail(fmt.Errorf("squill: %s Placeholder function is nil", b.label()))
	}
	b.d.placeholder = fn
	b.d.useFuncPlaceholder = true
	return b
}

// Pagination applies LIMIT/OFFSET/FETCH to an already rendered statement
// (required). limit/offset are uint64 and must be emitted as numeric literals.
func (b *DialectBuilder) Pagination(fn func(stmt string, limit, offset *uint64) (string, error)) *DialectBuilder {
	if fn == nil {
		return b.fail(fmt.Errorf("squill: %s Pagination function is nil", b.label()))
	}
	b.d.paginate = paginateFunc(fn)
	return b
}

// PaginationTies sets the WITH TIES paginator (optional). It is required when
// FeatureFetchWithTies is SupportNative; Build rejects that combination without
// the hook instead of failing only at ToSQL. The same uint64 numeric-literal
// contract as Pagination applies: limit/offset are type-safe and must not be
// interpolated from caller text.
func (b *DialectBuilder) PaginationTies(fn func(stmt string, limit, offset *uint64) (string, error)) *DialectBuilder {
	if fn == nil {
		return b.fail(fmt.Errorf("squill: %s PaginationTies function is nil", b.label()))
	}
	b.d.paginateTies = paginateFunc(fn)
	return b
}

// Name overrides the dialect name used in errors and diagnostics. It is mainly
// useful with DeriveDialect (for example MariaDB derived from MySQL): the
// rename is display-only and does not change the base family used by Owned or
// the pg/mysql/sqlite/oracle helper rules. An empty name is rejected.
func (b *DialectBuilder) Name(name string) *DialectBuilder {
	name = strings.TrimSpace(name)
	if name == "" {
		return b.fail(fmt.Errorf("squill: %s requires a non-empty name", b.label()))
	}
	b.d.name = name
	return b
}

// Features sets the capability matrix (required, one cell per AllFeatures).
func (b *DialectBuilder) Features(m map[Feature]SupportLevel) *DialectBuilder {
	if m == nil {
		return b.fail(fmt.Errorf("squill: %s Features map is nil", b.label()))
	}
	b.d.features = m
	return b
}

// Functions sets the custom dialect's function cells (optional). Entries are
// data only: SupportNative requires a valid SQL-identifier Name (rendered as
// Name(args...) through the render context), and SupportNone records a gap
// entry (optional Reason/Alternate) that fails closed at ToSQL. SupportEmulated
// is rejected because emulation lives in squill's built-in core cells. User
// defined Function ids are accepted in addition to core ids, as long as the id
// and native spelling validate; unknown names never become raw SQL. Functions
// omitted keep the fallback: portable standard-name helpers render their
// standard spelling, semantic functions fail closed.
func (b *DialectBuilder) Functions(m map[Function]FunctionCell) *DialectBuilder {
	if m == nil {
		return b.fail(fmt.Errorf("squill: %s Functions map is nil", b.label()))
	}
	b.d.functionCells = m
	return b
}

// Types maps logical Types to SQL type names (render-time; unmapped kinds fail
// closed). Entries may contain %d for VarChar/Char/Bit length or Decimal
// precision/scale, matching the built-in table.
func (b *DialectBuilder) Types(m map[Type]string) *DialectBuilder {
	if m == nil {
		return b.fail(fmt.Errorf("squill: %s Types map is nil", b.label()))
	}
	b.d.typeMap = make(map[typeKind]string, len(m))
	for t, name := range m {
		if err := t.validate(); err != nil {
			return b.fail(err)
		}
		b.d.typeMap[t.kind] = name
	}
	return b
}

// ParamBudgets declares server-side bind and IN-list limits (optional). Zero
// means no cap, matching the built-in paramBudget semantics; negative values are
// rejected. The caps are enforced fail-closed at render and enable
// InsertBuilder.Chunked / InChunked for the custom dialect. On a derived
// dialect this sets both caps explicitly, so restate an inherited cap there if
// it should remain.
func (b *DialectBuilder) ParamBudgets(maxParams, maxInList int) *DialectBuilder {
	if maxParams < 0 || maxInList < 0 {
		return b.fail(fmt.Errorf("squill: %s ParamBudgets values must be >= 0 (0 means no cap)", b.label()))
	}
	b.d.maxParamsCap = maxParams
	b.d.maxInListCap = maxInList
	return b
}

// Identity sets the identity/auto-increment styles.
func (b *DialectBuilder) Identity(style IdentityStyle) *DialectBuilder {
	b.d.identity = style
	return b
}

// Upsert sets the upsert syntax style.
func (b *DialectBuilder) Upsert(style UpsertStyle) *DialectBuilder {
	b.d.upsertStyle = style
	return b
}

// StringAgg sets the string-aggregation style.
func (b *DialectBuilder) StringAgg(style StringAggStyle) *DialectBuilder {
	b.d.stringAgg = style
	return b
}

// LockOfTables enables FOR UPDATE OF table/alias targets.
func (b *DialectBuilder) LockOfTables() *DialectBuilder {
	b.d.lockOf = lockOfTables
	return b
}

// LockOfColumns enables FOR UPDATE OF column targets.
func (b *DialectBuilder) LockOfColumns() *DialectBuilder {
	b.d.lockOf = lockOfColumns
	return b
}

// IntervalStandard enables INTERVAL 'n' UNIT literals/frames.
func (b *DialectBuilder) IntervalStandard() *DialectBuilder {
	b.d.interval = intervalStandard
	return b
}

// IntervalMySQL enables INTERVAL n UNIT literals/frames.
func (b *DialectBuilder) IntervalMySQL() *DialectBuilder {
	b.d.interval = intervalMySQLStyle
	return b
}

// JSONAgg sets the JSON array aggregate function name.
func (b *DialectBuilder) JSONAgg(fn string) *DialectBuilder {
	b.d.jsonAgg = fn
	return b
}

// BitXorOperator enables bitwise XOR with the given operator token.
func (b *DialectBuilder) BitXorOperator(op string) *DialectBuilder {
	b.d.bitXor = op
	return b
}

// TemporaryTable enables CREATE TEMPORARY TABLE with the given keyword.
func (b *DialectBuilder) TemporaryTable(keyword string) *DialectBuilder {
	b.d.tempKeyword = keyword
	return b
}

// GeneratedStored reports that generated columns support STORED.
func (b *DialectBuilder) GeneratedStored(stored bool) *DialectBuilder {
	b.d.generatedStored = stored
	return b
}

// IndexUsingAfterTable places USING method after the table name (PostgreSQL).
func (b *DialectBuilder) IndexUsingAfterTable() *DialectBuilder {
	b.d.indexUsing = indexUsingAfterTable
	return b
}

// IndexUsingAfterColumns places USING method after the column list (MySQL).
func (b *DialectBuilder) IndexUsingAfterColumns() *DialectBuilder {
	b.d.indexUsing = indexUsingAfterColumns
	return b
}

// IndexExpressionParens wraps functional index key parts in extra parentheses.
func (b *DialectBuilder) IndexExpressionParens() *DialectBuilder {
	b.d.indexExprParens = true
	return b
}

// SequenceValueFunction enables nextval('s')/currval('s').
func (b *DialectBuilder) SequenceValueFunction() *DialectBuilder {
	b.d.seqValue = sequenceValueFunction
	return b
}

// SequenceValueDot enables "s".NEXTVAL/"s".CURRVAL.
func (b *DialectBuilder) SequenceValueDot() *DialectBuilder {
	b.d.seqValue = sequenceValueDot
	return b
}

// SequenceCycleNeedsMax requires MaxValue() when cycling.
func (b *DialectBuilder) SequenceCycleNeedsMax() *DialectBuilder {
	b.d.seqCycleNeedsMax = true
	return b
}

// CycleRequiresUsing requires CycleUsing(path) for CTE CYCLE.
func (b *DialectBuilder) CycleRequiresUsing() *DialectBuilder {
	b.d.cycleUsing = true
	return b
}

// AlterAsAlterColumn uses ALTER COLUMN c TYPE t / SET DEFAULT / SET NOT NULL.
func (b *DialectBuilder) AlterAsAlterColumn() *DialectBuilder {
	b.d.alter = alterStylePostgres
	return b
}

// AlterAsModifyColumn uses MODIFY COLUMN.
func (b *DialectBuilder) AlterAsModifyColumn() *DialectBuilder {
	b.d.alter = alterStyleMySQL
	return b
}

// AlterAsModifyParen uses MODIFY (...).
func (b *DialectBuilder) AlterAsModifyParen() *DialectBuilder {
	b.d.alter = alterStyleOracle
	return b
}

// InsertModifiers sets the INSERT IGNORE / REPLACE prefixes.
func (b *DialectBuilder) InsertModifiers(ignore, replace string) *DialectBuilder {
	b.d.ignorePrefix = ignore
	b.d.replacePrefix = replace
	return b
}

// Cascade sets the DROP ... CASCADE / RESTRICT keywords (empty = unsupported).
func (b *DialectBuilder) Cascade(cascade, restrict string) *DialectBuilder {
	b.d.cascade = cascade
	b.d.restrict = restrict
	return b
}

// LikeEscape sets the literal appended after ESCAPE (e.g. E'\\' on PostgreSQL).
func (b *DialectBuilder) LikeEscape(literal string) *DialectBuilder {
	b.d.likeEscape = literal
	return b
}

// BackslashEscapes enables MySQL-style backslash escaping for inline string
// literals (also restricts them to ASCII for multibyte safety).
func (b *DialectBuilder) BackslashEscapes() *DialectBuilder {
	b.d.backslashEscapes = true
	return b
}

// RegexTilde renders RegexMatch as the PostgreSQL operator form (lhs ~ pat).
// It is required when FeatureRegexMatch is SupportNative.
func (b *DialectBuilder) RegexTilde() *DialectBuilder {
	b.d.rxStyle = regexTilde
	return b
}

// RegexFunc renders RegexMatch as REGEXP_LIKE(lhs, pat) (MySQL/Oracle form).
// It is required when FeatureRegexMatch is SupportNative.
func (b *DialectBuilder) RegexFunc() *DialectBuilder {
	b.d.rxStyle = regexFunc
	return b
}

// NullSafeEq enables the null-safe equality operator form for
// IsDistinctFrom/IsNotDistinctFrom when the dialect does not render those
// keywords natively (MySQL-style <=> instead of the explicit NULL emulation).
func (b *DialectBuilder) NullSafeEq() *DialectBuilder {
	b.d.nullSafeEq = true
	return b
}

// DropIndexOnTable enables DROP INDEX name ON table instead of DROP INDEX name.
func (b *DialectBuilder) DropIndexOnTable() *DialectBuilder {
	b.d.dropIndexOn = true
	return b
}

// LiteralBackslashUnsafe rejects backslashes in inline string literals (DDL
// defaults and StringAgg separators), matching PostgreSQL's unknown
// standard_conforming_strings posture. It only adds a rejection; it never
// enables a new literal spelling.
func (b *DialectBuilder) LiteralBackslashUnsafe() *DialectBuilder {
	b.d.literalBackslashUnsafe = true
	return b
}

// Build validates the configuration and returns the Dialect.
func (b *DialectBuilder) Build() (Dialect, error) {
	if b.err != nil {
		return nil, b.err
	}
	d := b.d
	label := b.label()
	if strings.TrimSpace(d.name) == "" {
		return nil, fmt.Errorf("squill: %s requires a non-empty name", label)
	}
	if d.quote == nil {
		return nil, fmt.Errorf("squill: %s requires Quote()", label)
	}
	if d.placeholder == nil {
		return nil, fmt.Errorf("squill: %s requires Placeholder()", label)
	}
	if d.paginate == nil {
		return nil, fmt.Errorf("squill: %s requires Pagination()", label)
	}
	if d.features == nil {
		return nil, fmt.Errorf("squill: %s requires Features() with one cell per Feature", label)
	}
	var missing []string
	known := make(map[Feature]bool, len(AllFeatures))
	for _, f := range AllFeatures {
		known[f] = true
		if _, ok := d.features[f]; !ok {
			missing = append(missing, string(f))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("squill: %s %s is missing feature cells: %s", label, d.name, strings.Join(missing, ", "))
	}
	for f, lvl := range d.features {
		if !known[f] {
			return nil, fmt.Errorf("squill: %s %s declares unknown feature %q (add it to AllFeatures)", label, d.name, f)
		}
		switch lvl {
		case SupportNone, SupportEmulated, SupportNative:
		default:
			return nil, fmt.Errorf("squill: %s %s: feature %q has invalid support level %d", label, d.name, f, lvl)
		}
	}
	// Copy the caller's maps so later mutation cannot change a built dialect.
	features := make(map[Feature]SupportLevel, len(d.features))
	for f, lvl := range d.features {
		features[f] = lvl
	}
	d.features = features
	// Native cells must not depend on data the builder cannot supply: fail at
	// Build instead of rendering *UnsupportedError only when a query uses the
	// feature.
	if d.features[FeatureFetchWithTies] == SupportNative && d.paginateTies == nil {
		return nil, fmt.Errorf("squill: %s %s: %s is SupportNative but PaginationTies() is not set", label, d.name, FeatureFetchWithTies)
	}
	if d.features[FeatureRegexMatch] == SupportNative && d.rxStyle == regexNone {
		return nil, fmt.Errorf("squill: %s %s: %s is SupportNative but RegexTilde() or RegexFunc() is not set", label, d.name, FeatureRegexMatch)
	}
	if d.typeMap != nil {
		types := make(map[typeKind]string, len(d.typeMap))
		for k, v := range d.typeMap {
			types[k] = v
		}
		d.typeMap = types
	}
	if d.functionCells != nil {
		cells, err := validateFunctionCells(label, d.name, d.functionCells)
		if err != nil {
			return nil, err
		}
		d.functionCells = cells
	}
	// Return a copy so later builder mutation cannot change an already-built
	// dialect. Maps were copied above; the struct copy isolates scalar hooks.
	built := *d
	return &built, nil
}

// validateFunctionCells checks and copies user-supplied function cells. Cell
// names are data: SupportNative needs a validated SQL identifier, SupportNone
// may carry a gap entry, and SupportEmulated is rejected. New user-defined
// Function ids are accepted as long as the id itself is a valid identifier;
// dialect-only and grammar-bound core ids keep their built-in-only rules.
func validateFunctionCells(label, dialectName string, cells map[Function]FunctionCell) (map[Function]FunctionCell, error) {
	out := make(map[Function]FunctionCell, len(cells))
	for fn, cell := range cells {
		if fn == "" || !sqlNameRe.MatchString(string(fn)) {
			return nil, fmt.Errorf("squill: %s %s: invalid function id %q", label, dialectName, fn)
		}
		spec, known := functionSpecs[fn]
		switch cell.Level {
		case SupportNative:
			if known {
				if spec.dialectOnly {
					return nil, fmt.Errorf("squill: %s %s: function %q is dialect-only (no core helper) and cannot be declared with SupportNative", label, dialectName, fn)
				}
				if !spec.customNative {
					return nil, fmt.Errorf("squill: %s %s: function %q requires dialect grammar and cannot be declared with SupportNative in a %s", label, dialectName, fn, label)
				}
			}
			if cell.Name == "" || !sqlNameRe.MatchString(cell.Name) {
				return nil, fmt.Errorf("squill: %s %s: function %q requires a valid SQL name for SupportNative (got %q)", label, dialectName, fn, cell.Name)
			}
		case SupportNone:
			if cell.Name != "" && !sqlNameRe.MatchString(cell.Name) {
				return nil, fmt.Errorf("squill: %s %s: function %q has invalid SQL name %q", label, dialectName, fn, cell.Name)
			}
		case SupportEmulated:
			return nil, fmt.Errorf("squill: %s %s: function %q cannot declare SupportEmulated (emulation is built-in only)", label, dialectName, fn)
		default:
			return nil, fmt.Errorf("squill: %s %s: function %q has invalid support level %d", label, dialectName, fn, cell.Level)
		}
		out[fn] = cell
	}
	return out, nil
}
