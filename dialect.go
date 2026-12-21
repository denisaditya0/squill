// package squill is a dialect-first, AST-based SQL query builder.
//
// Nothing in the expression tree knows about a database: the target dialect is
// fixed when you create a *DB factory (squill.New(squill.Postgres), pg.Default, ...)
// and resolved once at render time. Values are always bound; identifiers are
// quoted per dialect; features a dialect lacks are emulated when deterministic
// and rejected with *UnsupportedError otherwise.
package squill

import (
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

type dialect struct {
	id          dialectID
	name        string
	quote       func(string) string
	placeholder func(int) string
	paginate    paginateFunc
	identity    IdentityStyle
	upsertStyle UpsertStyle
	stringAgg   StringAggStyle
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
		id:          idPostgres,
		name:        "postgresql",
		quote:       quoteDouble,
		placeholder: dollarPlaceholder,
		paginate:    pagPostgres,
		identity:    IdentityGenerated,
		upsertStyle: UpsertStyleOnConflict,
		stringAgg:   StringAggPostgres,
	}

	MySQL Dialect = &dialect{
		id:          idMySQL,
		name:        "mysql",
		quote:       quoteBacktick,
		placeholder: questionPlaceholder,
		paginate:    pagMySQL,
		identity:    IdentityAutoIncrement,
		upsertStyle: UpsertStyleOnDuplicateKey,
		stringAgg:   StringAggMySQL,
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
	}

	// Oracle12 targets 12c and newer (OFFSET ... ROWS FETCH ... ROWS ONLY).
	Oracle12 Dialect = &dialect{
		id:          idOracle12,
		name:        "oracle (12c+)",
		quote:       quoteDouble,
		placeholder: colonPlaceholder,
		paginate:    pagOracle12,
		identity:    IdentityGenerated,
		upsertStyle: UpsertStyleMerge,
		stringAgg:   StringAggOracle,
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
	}

	// Oracle is an alias for Oracle12.
	Oracle Dialect = Oracle12
)
