// package squill is a dialect-first, AST-based SQL query builder.
//
// Nothing in the expression tree knows about a database: the target dialect is
// fixed when you create a *DB factory (squill.New(squill.Postgres), pg.Default, ...)
// and resolved once at render time. Values are always bound; identifiers are
// quoted per dialect; features a dialect lacks are emulated when deterministic
// and rejected with *UnsupportedError otherwise.
package squill

import (
	"errors"
	"fmt"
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

// lockOfStyle describes what FOR UPDATE OF takes: table names/aliases
// (PostgreSQL, MySQL) or columns (Oracle). It is dialect data, not a node
// check, so nodes never branch on a dialect name.
type lockOfStyle int

const (
	lockOfNone lockOfStyle = iota
	lockOfTables
	lockOfColumns
)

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
	id               dialectID
	name             string
	quote            func(string) string
	placeholder      func(int) string
	paginate         paginateFunc
	paginateTies     paginateFunc // nil when FETCH ... WITH TIES is unavailable
	identity         IdentityStyle
	upsertStyle      UpsertStyle
	stringAgg        StringAggStyle
	quoteChar        byte
	ph               placeholderStyle
	backslashEscapes bool       // MySQL-style backslash escaping in string literals
	nullSafeEq       bool       // MySQL <=> null-safe equality operator
	dropIndexOn      bool       // DROP INDEX name ON table (MySQL)
	rxStyle          regexStyle // regex match syntax when supported
	lockOf           lockOfStyle
	interval         intervalStyle
	jsonAgg          string
	bitXor           string
}

func (d *dialect) dropIndexNeedsTable() bool       { return d.dropIndexOn }
func (d *dialect) regexImplementation() regexStyle { return d.rxStyle }

func (d *dialect) appendQuoted(dst []byte, s string) []byte {
	q := d.quoteChar
	if q == 0 {
		return append(dst, d.quote(s)...)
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

// writeStringLiteral writes a dialect-safe single-quoted SQL string literal into
// c. MySQL/MariaDB (backslash escapes enabled by default) needs backslash
// doubling and quote doubling; PostgreSQL (standard_conforming_strings=on,
// the default), Oracle and SQLite use SQL-standard quote doubling. NUL bytes
// are rejected.
func (d *dialect) writeStringLiteral(c *ctx, s string) {
	for i := 0; i < len(s); i++ {
		if s[i] == 0 {
			c.fail(errors.New("squill: string literal contains a NUL byte"))
			return
		}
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

func (d *dialect) IdentityStyle() IdentityStyle   { return d.identity }
func (d *dialect) UpsertStyle() UpsertStyle       { return d.upsertStyle }
func (d *dialect) StringAggStyle() StringAggStyle { return d.stringAgg }

func (d *dialect) Name() string              { return d.name }
func (d *dialect) Quote(ident string) string { return d.quote(ident) }
func (d *dialect) Placeholder(n int) string  { return d.placeholder(n) }
func (d *dialect) Support(f Feature) SupportLevel {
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
		id:           idPostgres,
		name:         "postgresql",
		quote:        quoteDouble,
		placeholder:  dollarPlaceholder,
		paginate:     pagPostgres,
		paginateTies: pagFetchWithTies,
		identity:     IdentityGenerated,
		upsertStyle:  UpsertStyleOnConflict,
		stringAgg:    StringAggPostgres,
		quoteChar:    '"',
		ph:           placeholderDollar,
		rxStyle:      regexTilde,
		lockOf:       lockOfTables,
		interval:     intervalStandard,
		jsonAgg:      "JSON_AGG",
		bitXor:       "#",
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
	}

	SQLite Dialect = &dialect{
		id:          idSQLite,
		name:        "sqlite",
		quote:       quoteDouble,
		placeholder: questionPlaceholder,
		paginate:    pagSQLite,
		identity:    IdentitySQLite,
		upsertStyle: UpsertStyleOnConflict,
		stringAgg:   StringAggSQLite,
		quoteChar:   '"',
		ph:          placeholderQuestion,
		jsonAgg:     "json_group_array",
	}

	// Oracle12 targets 12c and newer (OFFSET ... ROWS FETCH ... ROWS ONLY).
	Oracle12 Dialect = &dialect{
		id:           idOracle12,
		name:         "oracle (12c+)",
		quote:        quoteDouble,
		placeholder:  colonPlaceholder,
		paginate:     pagOracle12,
		paginateTies: pagFetchWithTies,
		identity:     IdentityGenerated,
		upsertStyle:  UpsertStyleMerge,
		stringAgg:    StringAggOracle,
		quoteChar:    '"',
		ph:           placeholderColon,
		rxStyle:      regexFunc,
		lockOf:       lockOfColumns,
		interval:     intervalStandard,
		jsonAgg:      "JSON_ARRAYAGG",
	}

	// Oracle11 targets 11g and older (ROWNUM pagination emulation).
	Oracle11 Dialect = &dialect{
		id:          idOracle11,
		name:        "oracle (11g)",
		quote:       quoteDouble,
		placeholder: colonPlaceholder,
		paginate:    pagOracle11,
		identity:    IdentityNone,
		upsertStyle: UpsertStyleMerge,
		stringAgg:   StringAggOracle,
		quoteChar:   '"',
		ph:          placeholderColon,
		rxStyle:     regexFunc,
		lockOf:      lockOfColumns,
		interval:    intervalStandard,
	}

	// Oracle is an alias for Oracle12.
	Oracle Dialect = Oracle12
)
