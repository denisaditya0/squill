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
	d   *dialect
	err error
}

// NewDialect starts a custom dialect builder.
func NewDialect(name string) *DialectBuilder {
	if strings.TrimSpace(name) == "" {
		return &DialectBuilder{err: errors.New("squill: custom dialect requires a name")}
	}
	return &DialectBuilder{d: &dialect{name: name}}
}

func (b *DialectBuilder) fail(err error) *DialectBuilder {
	if b.err == nil {
		b.err = err
	}
	return b
}

// Quote sets identifier quoting (required).
func (b *DialectBuilder) Quote(fn func(string) string) *DialectBuilder {
	if fn == nil {
		return b.fail(errors.New("squill: custom dialect Quote function is nil"))
	}
	b.d.quote = fn
	return b
}

// Placeholder sets the bind marker for the n-th argument (required, 1-based).
func (b *DialectBuilder) Placeholder(fn func(int) string) *DialectBuilder {
	if fn == nil {
		return b.fail(errors.New("squill: custom dialect Placeholder function is nil"))
	}
	b.d.placeholder = fn
	b.d.useFuncPlaceholder = true
	return b
}

// Pagination applies LIMIT/OFFSET/FETCH to an already rendered statement
// (required). limit/offset are uint64 and must be emitted as numeric literals.
func (b *DialectBuilder) Pagination(fn func(stmt string, limit, offset *uint64) (string, error)) *DialectBuilder {
	if fn == nil {
		return b.fail(errors.New("squill: custom dialect Pagination function is nil"))
	}
	b.d.paginate = paginateFunc(fn)
	return b
}

// Features sets the capability matrix (required, one cell per AllFeatures).
func (b *DialectBuilder) Features(m map[Feature]SupportLevel) *DialectBuilder {
	if m == nil {
		return b.fail(errors.New("squill: custom dialect Features map is nil"))
	}
	b.d.features = m
	return b
}

// Functions sets the custom dialect's function cells (optional). Entries are
// data only: SupportNative requires a valid SQL-identifier Name (rendered as
// Name(args...) through the render context), and SupportNone records a gap
// entry (optional Reason/Alternate) that fails closed at ToSQL.
// SupportEmulated is rejected because emulation lives in squill's built-in
// core cells. Functions omitted keep the fallback: portable standard-name
// helpers render their standard spelling, semantic functions fail closed.
func (b *DialectBuilder) Functions(m map[Function]FunctionCell) *DialectBuilder {
	if m == nil {
		return b.fail(errors.New("squill: custom dialect Functions map is nil"))
	}
	b.d.functionCells = m
	return b
}

// Types maps logical Types to SQL type names (render-time; unmapped kinds fail
// closed). Entries may contain %d for VarChar/Char/Bit length or Decimal
// precision/scale, matching the built-in table.
func (b *DialectBuilder) Types(m map[Type]string) *DialectBuilder {
	if m == nil {
		return b.fail(errors.New("squill: custom dialect Types map is nil"))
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

// Build validates the configuration and returns the Dialect.
func (b *DialectBuilder) Build() (Dialect, error) {
	if b.err != nil {
		return nil, b.err
	}
	d := b.d
	if d.quote == nil {
		return nil, errors.New("squill: custom dialect requires Quote()")
	}
	if d.placeholder == nil {
		return nil, errors.New("squill: custom dialect requires Placeholder()")
	}
	if d.paginate == nil {
		return nil, errors.New("squill: custom dialect requires Pagination()")
	}
	if d.features == nil {
		return nil, errors.New("squill: custom dialect requires Features() with one cell per Feature")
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
		return nil, fmt.Errorf("squill: custom dialect %s is missing feature cells: %s", d.name, strings.Join(missing, ", "))
	}
	for f := range d.features {
		if !known[f] {
			return nil, fmt.Errorf("squill: custom dialect %s declares unknown feature %q (add it to AllFeatures)", d.name, f)
		}
	}
	// Copy the caller's maps so later mutation cannot change a built dialect.
	features := make(map[Feature]SupportLevel, len(d.features))
	for f, lvl := range d.features {
		features[f] = lvl
	}
	d.features = features
	if d.typeMap != nil {
		types := make(map[typeKind]string, len(d.typeMap))
		for k, v := range d.typeMap {
			types[k] = v
		}
		d.typeMap = types
	}
	if d.functionCells != nil {
		cells := make(map[Function]FunctionCell, len(d.functionCells))
		for fn, cell := range d.functionCells {
			spec, ok := functionSpecs[fn]
			if !ok {
				return nil, fmt.Errorf("squill: custom dialect %s declares unknown function %q (see AllFunctions)", d.name, fn)
			}
			switch cell.Level {
			case SupportNative:
				if spec.dialectOnly {
					return nil, fmt.Errorf("squill: custom dialect %s: function %q is dialect-only (no core helper) and cannot be declared with SupportNative", d.name, fn)
				}
				if !spec.customNative {
					return nil, fmt.Errorf("squill: custom dialect %s: function %q requires dialect grammar and cannot be declared with SupportNative in a custom dialect", d.name, fn)
				}
				if cell.Name == "" || !sqlNameRe.MatchString(cell.Name) {
					return nil, fmt.Errorf("squill: custom dialect %s: function %q requires a valid SQL name for SupportNative (got %q)", d.name, fn, cell.Name)
				}
			case SupportNone:
				if cell.Name != "" && !sqlNameRe.MatchString(cell.Name) {
					return nil, fmt.Errorf("squill: custom dialect %s: function %q has invalid SQL name %q", d.name, fn, cell.Name)
				}
			case SupportEmulated:
				return nil, fmt.Errorf("squill: custom dialect %s: function %q cannot declare SupportEmulated (emulation is built-in only)", d.name, fn)
			default:
				return nil, fmt.Errorf("squill: custom dialect %s: function %q has invalid support level %d", d.name, fn, cell.Level)
			}
			cells[fn] = cell
		}
		d.functionCells = cells
	}
	return d, nil
}
