package squill

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
)

// UnsupportedError is returned when a query uses a feature the target dialect
// does not support and that cannot be emulated deterministically.
type UnsupportedError struct {
	Dialect string
	Feature Feature
}

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("squill: %s is not supported by dialect %s", e.Feature, e.Dialect)
}

// Dialect describes how to render SQL for one database.
type Dialect interface {
	Name() string
	Quote(ident string) string
	// Placeholder returns the bind marker for the n-th argument (1-based).
	Placeholder(n int) string
	// Support reports how this dialect handles f: native, emulated, or
	// unsupported. See featureSupport.
	Support(f Feature) SupportLevel
	// Supports reports whether f is natively supported by the dialect.
	// Emulated features return false here even though the builder makes them
	// work; use Support to distinguish emulated from unsupported.
	Supports(f Feature) bool
	// CompilePagination applies LIMIT/OFFSET to an already rendered statement.
	// Limit and offset are always inlined as numeric literals (they are uint64,
	// so this is injection-safe) which also avoids Oracle 12.1 bind quirks.
	CompilePagination(stmt string, limit, offset *uint64) (string, error)
	// RenderType renders a logical column Type as SQL for this dialect.
	RenderType(t Type) (string, error)
	// IdentityStyle reports how this dialect renders Identity columns.
	IdentityStyle() IdentityStyle
	// UpsertStyle reports which upsert syntax the dialect uses.
	UpsertStyle() UpsertStyle
	// StringAggStyle reports which string-aggregation syntax the dialect uses.
	StringAggStyle() StringAggStyle
}

type paginateFunc func(stmt string, limit, offset *uint64) (string, error)

// tiesPaginator is implemented by dialects that can express
// FETCH FIRST n ROWS WITH TIES. It is optional so external Dialect
// implementations keep compiling; a dialect without it reports
// FeatureFetchWithTies as unsupported.
type tiesPaginator interface {
	CompilePaginationTies(stmt string, limit, offset *uint64) (string, error)
}

// paramBudget is implemented by dialects whose server rejects a statement over
// a bind or IN-list count. 0 means no cap. It is optional so external Dialect
// implementations keep compiling; without it a dialect is treated as uncapped
// and the builders leave the statement as written.
//
// The limits are server behaviour, not query syntax, so they are not
// featureSupport cells: no rendering path branches on them. They are enforced
// fail-closed (an over-budget statement returns an error instead of being split
// or silently rewritten).
type paramBudget interface {
	maxParams() int // statement-wide binds, 0 = no cap
	maxInList() int // expressions in one IN (...) list, 0 = no cap
}

// lockOfStyle describes what FOR UPDATE OF takes: table names/aliases
// (PostgreSQL, MySQL) or columns (Oracle). It is dialect data, not a node
// check, so nodes never branch on a dialect name.
type lockOfStyle int

const (
	lockOfNone lockOfStyle = iota
	lockOfTables
	lockOfColumns
)

type likeEscapeWriter interface {
	likeEscapeLiteral() string
}

type lockOfStyler interface {
	lockOfTargetStyle() lockOfStyle
}

// intervalStyle describes how a dialect spells INTERVAL literals.
type intervalStyle int

const (
	intervalNone       intervalStyle = iota
	intervalStandard                 // INTERVAL '1' DAY (PostgreSQL, Oracle)
	intervalMySQLStyle               // INTERVAL 1 DAY (MySQL)
)

type intervalStyler interface {
	intervalLiteralStyle() intervalStyle
}

// jsonAggNamer reports the dialect's JSON-array aggregation function name
// ("JSON_AGG", "JSON_ARRAYAGG", "json_group_array"); empty means unsupported.
type jsonAggNamer interface {
	jsonAggFunc() string
}

// bitXorNamer reports the dialect's bitwise XOR operator (PostgreSQL "#",
// MySQL "^"); empty means the dialect has no bitwise XOR.
type bitXorNamer interface {
	bitXorOperator() string
}

// alterStyle describes the ALTER TABLE column-action spellings.
type alterStyle int

const (
	alterStyleNone     alterStyle = iota
	alterStylePostgres            // ALTER COLUMN c TYPE t / SET DEFAULT / SET NOT NULL
	alterStyleMySQL               // MODIFY COLUMN c t / ALTER COLUMN c SET DEFAULT
	alterStyleOracle              // MODIFY (c t [DEFAULT v] [NOT NULL|NULL])
)

type alterStyler interface {
	alterColumnStyle() alterStyle
}

// sequenceStyler reports whether CYCLE requires an explicit MAXVALUE.
type sequenceStyler interface {
	sequenceCycleNeedsMax() bool
}

// cascadeStyler reports the keywords for DROP ... CASCADE / RESTRICT
// ("CASCADE"/"RESTRICT", Oracle "CASCADE CONSTRAINTS" with no RESTRICT); empty
// means unsupported.
type cascadeStyler interface {
	cascadeKeyword() string
	restrictKeyword() string
}

// indexUsingPlacer reports where an index USING method is written:
// indexUsingAfterTable (PostgreSQL: ON t USING m (...)) or
// indexUsingAfterColumns (MySQL: ON t (...) USING m); indexUsingNone otherwise.
type indexUsingPlacer interface {
	indexUsingPlacement() indexUsingPlace
}

// sequenceValueStyler reports how NEXTVAL/CURRVAL render: sequenceValueFunction
// (PostgreSQL nextval('s')) or sequenceValueDot (Oracle s.NEXTVAL).
type sequenceValueStyler interface {
	sequenceValueStyle() sequenceValueStyle
}

// cycleClauser reports whether CYCLE requires a USING path column
// (PostgreSQL 14+; Oracle has no USING form).
type cycleClauser interface {
	cycleRequiresUsing() bool
}

// indexUsingPlace is where an index USING method is written.
type indexUsingPlace int

const (
	indexUsingNone         indexUsingPlace = iota
	indexUsingAfterTable                   // PostgreSQL: ON t USING m (cols)
	indexUsingAfterColumns                 // MySQL: ON t (cols) USING m
)

// sequenceValueStyle is how NEXTVAL/CURRVAL render.
type sequenceValueStyle int

const (
	sequenceValueNone     sequenceValueStyle = iota
	sequenceValueFunction                    // nextval('s') / currval('s')
	sequenceValueDot                         // "s".NEXTVAL
)

// insertModifier reports a dialect's INSERT modifiers ("" = unsupported):
// "INSERT IGNORE INTO" / "INSERT OR IGNORE INTO" and "REPLACE INTO" /
// "INSERT OR REPLACE INTO".
type insertModifier interface {
	insertModifierPrefixes() (ignore, replace string)
}

// tempTabler reports the keyword used before TABLE for temporary tables
// ("TEMPORARY", "GLOBAL TEMPORARY"); empty means unsupported.
type tempTabler interface {
	tempTableKeyword() string
}

// generatedColumnStyler reports whether generated columns are STORED
// (PostgreSQL/MySQL/SQLite) or VIRTUAL only (Oracle).
type generatedColumnStyler interface {
	generatedStoredColumns() bool
}

type placeholderStyle int

const (
	placeholderQuestion placeholderStyle = iota
	placeholderDollar
	placeholderColon
)

// Optional fast-path interfaces implemented by the built-in dialect. External
// Dialect implementations keep using Quote/Placeholder.
type identAppender interface {
	appendQuoted(dst []byte, s string) []byte
}

type placeholderAppender interface {
	appendPlaceholder(dst []byte, n int) []byte
}

type stringLiteralWriter interface {
	writeStringLiteral(c *ctx, s string)
}

// literalWriter is implemented by built-in dialects for ToRawSQL. External
// Dialect implementations cannot satisfy the unexported method and fail closed.
type literalWriter interface {
	writeLiteral(c *ctx, v any, pos int)
}

// literalTextLimiter optionally caps the rendered text length of a literal SQL
// statement (Oracle's 64 KB statement text limit).
type literalTextLimiter interface {
	maxLiteralBytes() int
}

// byteaLiteralStyle is how a dialect spells a binary literal.
type byteaLiteralStyle int

const (
	byteaLiteralNone byteaLiteralStyle = iota
	byteaLiteralPostgres
	byteaLiteralMySQL
	byteaLiteralSQLite
	byteaLiteralOracle
)

type nullSafeEqualer interface {
	nullSafeEqual() bool
}

type dropIndexTabler interface {
	dropIndexNeedsTable() bool
}

type regexStyle int

const (
	regexNone regexStyle = iota
	regexTilde
	regexFunc
)

type regexImplementer interface {
	regexImplementation() regexStyle
}

type dialect struct {
	id                     dialectID
	name                   string
	quote                  func(string) string
	placeholder            func(int) string
	paginate               paginateFunc
	paginateTies           paginateFunc // nil when FETCH ... WITH TIES is unavailable
	identity               IdentityStyle
	upsertStyle            UpsertStyle
	stringAgg              StringAggStyle
	quoteChar              byte
	ph                     placeholderStyle
	backslashEscapes       bool       // MySQL-style backslash escaping in string literals
	literalBackslashUnsafe bool       // reject backslash in inline literals (PostgreSQL standard_conforming_strings)
	nullSafeEq             bool       // MySQL <=> null-safe equality operator
	dropIndexOn            bool       // DROP INDEX name ON table (MySQL)
	rxStyle                regexStyle // regex match syntax when supported
	lockOf                 lockOfStyle
	interval               intervalStyle
	jsonAgg                string
	bitXor                 string
	alter                  alterStyle
	tempKeyword            string
	generatedStored        bool // STORED generated columns (false = VIRTUAL only)
	indexExprParens        bool // expression indexes need extra parentheses (MySQL)
	seqCycleNeedsMax       bool // CYCLE requires an explicit MAXVALUE (Oracle)
	ignorePrefix           string
	replacePrefix          string
	cascade                string
	restrict               string
	likeEscape             string // literal appended after ESCAPE (PostgreSQL E'\\')
	indexUsing             indexUsingPlace
	seqValue               sequenceValueStyle
	cycleUsing             bool
	features               map[Feature]SupportLevel  // custom dialect cells
	row                    map[Feature]SupportLevel  // built-in capability row, resolved once
	typeMap                map[typeKind]string       // custom type names
	functionCells          map[Function]FunctionCell // custom dialect function cells
	useFuncPlaceholder     bool                      // append placeholders via placeholder func
	maxParamsCap           int                       // bind budget, 0 = no cap
	maxInListCap           int                       // IN-list budget, 0 = no cap
	literalEnabled         bool                      // built-in literal SQL writer (ToRawSQL)
	byteaLiteral           byteaLiteralStyle         // dialect hex/binary literal spelling
	literalTextLimit       int                       // literal SQL text byte cap, 0 = none
	derivedFrom            *dialect                  // base when built with DeriveDialect (never mutated)
}

func (d *dialect) maxParams() int { return d.maxParamsCap }
func (d *dialect) maxInList() int { return d.maxInListCap }

func (d *dialect) dropIndexNeedsTable() bool       { return d.dropIndexOn }
func (d *dialect) regexImplementation() regexStyle { return d.rxStyle }

func (d *dialect) appendQuoted(dst []byte, s string) []byte {
	q := d.quoteChar
	if q == 0 {
		return append(dst, d.quote(s)...)
	}
	if strings.IndexByte(s, q) < 0 {
		// Common case: no quote character to double. One scan plus two bulk
		// appends beats the per-byte copy loop below.
		dst = append(dst, q)
		dst = append(dst, s...)
		return append(dst, q)
	}
	dst = append(dst, q)
	for i := 0; i < len(s); i++ {
		if s[i] == q {
			dst = append(dst, q)
		}
		dst = append(dst, s[i])
	}
	return append(dst, q)
}

func (d *dialect) appendPlaceholder(dst []byte, n int) []byte {
	if d.useFuncPlaceholder {
		return append(dst, d.placeholder(n)...)
	}
	switch d.ph {
	case placeholderDollar:
		dst = append(dst, '$')
		return strconv.AppendInt(dst, int64(n), 10)
	case placeholderColon:
		dst = append(dst, ':')
		return strconv.AppendInt(dst, int64(n), 10)
	default:
		return append(dst, '?')
	}
}

func (d *dialect) nullSafeEqual() bool { return d.nullSafeEq }

// checkStringLiteral validates a single-quoted SQL string literal for the
// dialect's escaping rules. It never includes the value in its error.
func (d *dialect) checkStringLiteral(s string) error {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			return errors.New("string literal contains a NUL byte")
		}
	}
	if d.literalBackslashUnsafe {
		// PostgreSQL only treats backslash literally when
		// standard_conforming_strings is on (the default since 9.1, but the
		// server setting is unknown to the builder). Reject instead of risking
		// "\'" escaping the closing quote on legacy settings.
		for i := 0; i < len(s); i++ {
			if s[i] == '\\' {
				return fmt.Errorf("%s dialect: string literals cannot contain a backslash (standard_conforming_strings may be off); use a bound value", d.name)
			}
		}
	}
	if d.backslashEscapes {
		// MySQL client charsets such as GBK/SJIS can encode a multibyte
		// character whose trailing byte is 0x5c (backslash). Bytewise
		// backslash doubling then consumes the terminator and can break out of
		// the literal, so MySQL inline literals are restricted to ASCII. Use a
		// bound value wherever the dialect permits one; literal sinks
		// (DDL defaults, StringAgg separators) must stay ASCII constants.
		for i := 0; i < len(s); i++ {
			if s[i] >= 0x80 {
				return errors.New("MySQL string literals must be ASCII (multibyte client charsets make backslash escaping unsafe)")
			}
		}
	}
	return nil
}

// writeStringLiteral writes a dialect-safe single-quoted SQL string literal into
// c. MySQL/MariaDB (backslash escapes enabled by default) needs backslash
// doubling and quote doubling; PostgreSQL (standard_conforming_strings=on,
// the default), Oracle and SQLite use SQL-standard quote doubling. NUL bytes
// are rejected.
func (d *dialect) writeStringLiteral(c *ctx, s string) {
	if err := d.checkStringLiteral(s); err != nil {
		c.fail(fmt.Errorf("squill: %v", err))
		return
	}
	c.writeByte('\'')
	if d.backslashEscapes {
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\\':
				c.write("\\\\")
			case '\'':
				c.write("''")
			default:
				c.writeByte(s[i])
			}
		}
	} else {
		for i := 0; i < len(s); i++ {
			if s[i] == '\'' {
				c.write("''")
			} else {
				c.writeByte(s[i])
			}
		}
	}
	c.writeByte('\'')
}

func (d *dialect) maxLiteralBytes() int { return d.literalTextLimit }

const hexDigits = "0123456789abcdef"

func appendHexBytes(buf, data []byte) []byte {
	for _, b := range data {
		buf = append(buf, hexDigits[b>>4], hexDigits[b&0x0f])
	}
	return buf
}

// writeLiteral renders one bound value as a dialect SQL literal for ToRawSQL.
// It fails closed for values whose literal cannot be determined safely; errors
// name the argument position and Go type, never the value itself.
func (d *dialect) writeLiteral(c *ctx, v any, pos int) {
	if !d.literalEnabled {
		c.fail(fmt.Errorf("squill: ToRawSQL: dialect %s does not support literal SQL rendering; use ToSQL with a bind-capable transport", d.name))
		return
	}
	fail := func(format string, args ...any) {
		c.fail(fmt.Errorf("squill: ToRawSQL: argument #%d (%T) for %s: %s", pos, v, d.name, fmt.Sprintf(format, args...)))
	}
	switch x := v.(type) {
	case nil:
		c.write("NULL")
	case bool:
		if !d.Supports(FeatureBoolLiteral) {
			fail("boolean literals are not supported; use ToSQL with a bind-capable transport")
			return
		}
		if x {
			c.write("TRUE")
		} else {
			c.write("FALSE")
		}
	case int:
		c.write(strconv.FormatInt(int64(x), 10))
	case int8:
		c.write(strconv.FormatInt(int64(x), 10))
	case int16:
		c.write(strconv.FormatInt(int64(x), 10))
	case int32:
		c.write(strconv.FormatInt(int64(x), 10))
	case int64:
		c.write(strconv.FormatInt(x, 10))
	case uint:
		c.write(strconv.FormatUint(uint64(x), 10))
	case uint8:
		c.write(strconv.FormatUint(uint64(x), 10))
	case uint16:
		c.write(strconv.FormatUint(uint64(x), 10))
	case uint32:
		c.write(strconv.FormatUint(uint64(x), 10))
	case uint64:
		c.write(strconv.FormatUint(x, 10))
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			fail("non-finite float values have no SQL literal")
			return
		}
		c.write(strconv.FormatFloat(f, 'g', -1, 32))
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			fail("non-finite float values have no SQL literal")
			return
		}
		c.write(strconv.FormatFloat(x, 'g', -1, 64))
	case string:
		if err := d.checkStringLiteral(x); err != nil {
			fail("%v", err)
			return
		}
		d.writeStringLiteral(c, x)
	case []byte:
		if x == nil {
			c.write("NULL")
			return
		}
		switch d.byteaLiteral {
		case byteaLiteralPostgres:
			// E'\\x..' yields the bytea hex input '\x..' independent of
			// standard_conforming_strings; only hex digits are interpolated.
			c.write("E'\\\\x")
			c.buf = appendHexBytes(c.buf, x)
			c.write("'::bytea")
		case byteaLiteralMySQL, byteaLiteralSQLite:
			c.write("X'")
			c.buf = appendHexBytes(c.buf, x)
			c.writeByte('\'')
		case byteaLiteralOracle:
			c.write("HEXTORAW('")
			c.buf = appendHexBytes(c.buf, x)
			c.write("')")
		default:
			fail("binary literals are not supported")
		}
	default:
		fail("value type has no supported SQL literal; use ToSQL with a bind-capable transport")
	}
}

func (d *dialect) IdentityStyle() IdentityStyle   { return d.identity }
func (d *dialect) UpsertStyle() UpsertStyle       { return d.upsertStyle }
func (d *dialect) StringAggStyle() StringAggStyle { return d.stringAgg }

func (d *dialect) Name() string              { return d.name }
func (d *dialect) Quote(ident string) string { return d.quote(ident) }
func (d *dialect) Placeholder(n int) string  { return d.placeholder(n) }
func (d *dialect) Support(f Feature) SupportLevel {
	if d.features != nil {
		if lvl, ok := d.features[f]; ok {
			return lvl
		}
		return SupportNone
	}
	// row is featureSupport[d.id] resolved once at startup, so a capability
	// check on a render hot path is a single map lookup instead of two.
	if d.row != nil {
		return d.row[f]
	}
	return featureSupport[d.id][f]
}
func (d *dialect) Supports(f Feature) bool { return d.Support(f) == SupportNative }
func (d *dialect) CompilePagination(stmt string, limit, offset *uint64) (string, error) {
	return d.paginate(stmt, limit, offset)
}

func (d *dialect) CompilePaginationTies(stmt string, limit, offset *uint64) (string, error) {
	if d.paginateTies == nil {
		return "", &UnsupportedError{Dialect: d.name, Feature: FeatureFetchWithTies}
	}
	return d.paginateTies(stmt, limit, offset)
}

func (d *dialect) lockOfTargetStyle() lockOfStyle { return d.lockOf }

func (d *dialect) intervalLiteralStyle() intervalStyle { return d.interval }

func (d *dialect) jsonAggFunc() string { return d.jsonAgg }

func (d *dialect) bitXorOperator() string { return d.bitXor }

func (d *dialect) alterColumnStyle() alterStyle { return d.alter }

func (d *dialect) insertModifierPrefixes() (ignore, replace string) {
	return d.ignorePrefix, d.replacePrefix
}

func (d *dialect) tempTableKeyword() string { return d.tempKeyword }

func (d *dialect) generatedStoredColumns() bool { return d.generatedStored }

func (d *dialect) sequenceCycleNeedsMax() bool { return d.seqCycleNeedsMax }

func (d *dialect) cascadeKeyword() string { return d.cascade }

func (d *dialect) restrictKeyword() string { return d.restrict }

func (d *dialect) likeEscapeLiteral() string { return d.likeEscape }

func (d *dialect) indexUsingPlacement() indexUsingPlace { return d.indexUsing }

func (d *dialect) sequenceValueStyle() sequenceValueStyle { return d.seqValue }

func (d *dialect) cycleRequiresUsing() bool { return d.cycleUsing }

func (d *dialect) indexExpressionParens() bool { return d.indexExprParens }

func quoteDouble(s string) string    { return `"` + strings.ReplaceAll(s, `"`, `""`) + `"` }
func quoteBacktick(s string) string  { return "`" + strings.ReplaceAll(s, "`", "``") + "`" }
func dollarPlaceholder(n int) string { return "$" + strconv.Itoa(n) }
func colonPlaceholder(n int) string  { return ":" + strconv.Itoa(n) }
func questionPlaceholder(int) string { return "?" }

// limitOffset is shared by dialects that use LIMIT/OFFSET syntax.
// offsetOnly is emitted after OFFSET when the dialect cannot express OFFSET
// without LIMIT (mysql needs a huge literal, sqlite -1). Empty string means
// plain "OFFSET n" is valid.
func limitOffset(stmt string, limit, offset *uint64, offsetOnly string) (string, error) {
	switch {
	case limit != nil && offset != nil:
		return fmt.Sprintf("%s LIMIT %d OFFSET %d", stmt, *limit, *offset), nil
	case limit != nil:
		return fmt.Sprintf("%s LIMIT %d", stmt, *limit), nil
	case offset != nil:
		if offsetOnly == "" {
			return fmt.Sprintf("%s OFFSET %d", stmt, *offset), nil
		}
		return fmt.Sprintf("%s LIMIT %s OFFSET %d", stmt, offsetOnly, *offset), nil
	default:
		return stmt, nil
	}
}

func pagPostgres(stmt string, limit, offset *uint64) (string, error) {
	return limitOffset(stmt, limit, offset, "")
}

func pagMySQL(stmt string, limit, offset *uint64) (string, error) {
	return limitOffset(stmt, limit, offset, "18446744073709551615")
}

func pagSQLite(stmt string, limit, offset *uint64) (string, error) {
	return limitOffset(stmt, limit, offset, "-1")
}

// pagOracle12 uses the 12c+ row_limiting_clause.
func pagOracle12(stmt string, limit, offset *uint64) (string, error) {
	if limit == nil && offset == nil {
		return stmt, nil
	}
	var b strings.Builder
	b.WriteString(stmt)
	if offset != nil {
		fmt.Fprintf(&b, " OFFSET %d ROWS", *offset)
	}
	if limit != nil {
		if offset != nil {
			fmt.Fprintf(&b, " FETCH NEXT %d ROWS ONLY", *limit)
		} else {
			fmt.Fprintf(&b, " FETCH FIRST %d ROWS ONLY", *limit)
		}
	}
	return b.String(), nil
}

// pagFetchWithTies renders OFFSET/FETCH FIRST n ROWS WITH TIES, shared by the
// dialects that support it (PostgreSQL 13+, Oracle 12c+). WITH TIES always
// requires LIMIT and ORDER BY; the builder validates both before rendering.
func pagFetchWithTies(stmt string, limit, offset *uint64) (string, error) {
	if limit == nil {
		return "", errors.New("squill: WITH TIES requires a limit")
	}
	var b strings.Builder
	b.WriteString(stmt)
	if offset != nil {
		fmt.Fprintf(&b, " OFFSET %d ROWS", *offset)
	}
	fmt.Fprintf(&b, " FETCH FIRST %d ROWS WITH TIES", *limit)
	return b.String(), nil
}

// pagOracle11 emulates LIMIT/OFFSET with nested ROWNUM predicates.
func pagOracle11(stmt string, limit, offset *uint64) (string, error) {
	switch {
	case limit == nil && offset == nil:
		return stmt, nil
	case offset == nil:
		return fmt.Sprintf("SELECT * FROM (%s) sqlb_w WHERE ROWNUM <= %d", stmt, *limit), nil
	case limit == nil:
		return fmt.Sprintf("SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (%s) sqlb_w) WHERE sqlb_rn > %d", stmt, *offset), nil
	default:
		max := *limit + *offset
		if max < *limit {
			return "", fmt.Errorf("squill: limit + offset overflows uint64")
		}
		return fmt.Sprintf("SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (%s) sqlb_w WHERE ROWNUM <= %d) WHERE sqlb_rn > %d", stmt, max, *offset), nil
	}
}

// Built-in dialects.
var (
	Postgres Dialect = &dialect{
		id:                     idPostgres,
		name:                   "postgresql",
		quote:                  quoteDouble,
		placeholder:            dollarPlaceholder,
		paginate:               pagPostgres,
		paginateTies:           pagFetchWithTies,
		identity:               IdentityGenerated,
		upsertStyle:            UpsertStyleOnConflict,
		stringAgg:              StringAggPostgres,
		quoteChar:              '"',
		ph:                     placeholderDollar,
		rxStyle:                regexTilde,
		lockOf:                 lockOfTables,
		interval:               intervalStandard,
		jsonAgg:                "JSON_AGG",
		bitXor:                 "#",
		cascade:                "CASCADE",
		indexUsing:             indexUsingAfterTable,
		restrict:               "RESTRICT",
		literalBackslashUnsafe: true,
		likeEscape:             "E'\\\\'",
		seqValue:               sequenceValueFunction,
		cycleUsing:             true,
		alter:                  alterStylePostgres,
		tempKeyword:            "TEMPORARY",
		generatedStored:        true,
		// PostgreSQL rejects a statement with more than 65,535 bind
		// parameters. There is no separate IN-list limit.
		maxParamsCap:   65535,
		literalEnabled: true,
		byteaLiteral:   byteaLiteralPostgres,
	}

	MySQL Dialect = &dialect{
		id:               idMySQL,
		name:             "mysql",
		quote:            quoteBacktick,
		placeholder:      questionPlaceholder,
		paginate:         pagMySQL,
		identity:         IdentityAutoIncrement,
		upsertStyle:      UpsertStyleOnDuplicateKey,
		stringAgg:        StringAggMySQL,
		quoteChar:        '`',
		ph:               placeholderQuestion,
		backslashEscapes: true,
		nullSafeEq:       true,
		dropIndexOn:      true,
		rxStyle:          regexFunc,
		lockOf:           lockOfTables,
		interval:         intervalMySQLStyle,
		jsonAgg:          "JSON_ARRAYAGG",
		bitXor:           "^",
		cascade:          "",
		indexUsing:       indexUsingAfterColumns,
		seqValue:         sequenceValueNone,
		alter:            alterStyleMySQL,
		tempKeyword:      "TEMPORARY",
		generatedStored:  true,
		indexExprParens:  true,
		ignorePrefix:     "INSERT IGNORE INTO",
		replacePrefix:    "REPLACE INTO",
		// MySQL rejects a prepared statement over 65,535 placeholders; its
		// packet limit is a separate, deployment-specific ceiling.
		maxParamsCap:   65535,
		literalEnabled: true,
		byteaLiteral:   byteaLiteralMySQL,
	}

	SQLite Dialect = &dialect{
		id:              idSQLite,
		name:            "sqlite",
		quote:           quoteDouble,
		placeholder:     questionPlaceholder,
		paginate:        pagSQLite,
		identity:        IdentitySQLite,
		upsertStyle:     UpsertStyleOnConflict,
		stringAgg:       StringAggSQLite,
		quoteChar:       '"',
		ph:              placeholderQuestion,
		jsonAgg:         "json_group_array",
		cascade:         "",
		seqValue:        sequenceValueNone,
		tempKeyword:     "TEMPORARY",
		generatedStored: true,
		ignorePrefix:    "INSERT OR IGNORE INTO",
		replacePrefix:   "INSERT OR REPLACE INTO",
		// SQLite's SQLITE_MAX_VARIABLE_NUMBER is 32,766 since 3.32 (999
		// before). There is no separate IN-list limit.
		maxParamsCap:   32766,
		literalEnabled: true,
		byteaLiteral:   byteaLiteralSQLite,
	}

	// Oracle12 targets 12c and newer (OFFSET ... ROWS FETCH ... ROWS ONLY).
	Oracle12 Dialect = &dialect{
		id:               idOracle12,
		name:             "oracle (12c+)",
		quote:            quoteDouble,
		placeholder:      colonPlaceholder,
		paginate:         pagOracle12,
		paginateTies:     pagFetchWithTies,
		identity:         IdentityGenerated,
		upsertStyle:      UpsertStyleMerge,
		alter:            alterStyleOracle,
		tempKeyword:      "GLOBAL TEMPORARY",
		generatedStored:  false,
		seqCycleNeedsMax: true,
		cascade:          "CASCADE CONSTRAINTS",
		seqValue:         sequenceValueDot,
		stringAgg:        StringAggOracle,
		quoteChar:        '"',
		ph:               placeholderColon,
		rxStyle:          regexFunc,
		lockOf:           lockOfColumns,
		interval:         intervalStandard,
		jsonAgg:          "JSON_ARRAYAGG",
		// Oracle rejects a statement over 65,535 binds, and a single IN list
		// over 1,000 expressions (a subquery in IN is not limited).
		maxParamsCap:   65535,
		maxInListCap:   1000,
		literalEnabled: true,
		byteaLiteral:   byteaLiteralOracle,
		// Oracle SQL statement text is capped at 64 KB.
		literalTextLimit: 64 * 1024,
	}

	// Oracle11 targets 11g and older (ROWNUM pagination emulation).
	Oracle11 Dialect = &dialect{
		id:               idOracle11,
		name:             "oracle (11g)",
		quote:            quoteDouble,
		placeholder:      colonPlaceholder,
		paginate:         pagOracle11,
		identity:         IdentityNone,
		upsertStyle:      UpsertStyleMerge,
		alter:            alterStyleOracle,
		tempKeyword:      "GLOBAL TEMPORARY",
		generatedStored:  false,
		seqCycleNeedsMax: true,
		cascade:          "CASCADE CONSTRAINTS",
		seqValue:         sequenceValueDot,
		stringAgg:        StringAggOracle,
		quoteChar:        '"',
		ph:               placeholderColon,
		rxStyle:          regexFunc,
		lockOf:           lockOfColumns,
		interval:         intervalStandard,
		// Same server limits as 12c; pagination differs only.
		maxParamsCap:     65535,
		maxInListCap:     1000,
		literalEnabled:   true,
		byteaLiteral:     byteaLiteralOracle,
		literalTextLimit: 64 * 1024,
	}

	// Oracle is an alias for Oracle12.
	Oracle Dialect = Oracle12
)

// init resolves each built-in dialect's capability row once, so every
// Support/Supports check on a render path is a single map lookup instead of
// two. Custom dialects keep their own feature map and are left alone.
func init() {
	for _, d := range BuiltinDialects() {
		if b, ok := d.(*dialect); ok && b.features == nil {
			b.row = featureSupport[b.id]
		}
	}
}
