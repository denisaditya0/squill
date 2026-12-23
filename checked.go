package squill

import (
	"errors"
	"fmt"
	"math"
	"reflect"
	"unicode/utf8"
)

type sqlKind int

const (
	sqlKindNone sqlKind = iota
	sqlKindSigned
	sqlKindUnsigned
	sqlKindText
)

// SQLType describes the SQL value domain of a column for NewFieldChecked.
// Integer domains are the SQL integer widths (int2/int4/int8 and the unsigned
// variants); text domains carry a maximum character length. A zero SQLType is
// invalid and fails closed when used.
//
// The type is the column's declared SQL type, which is dialect-derived data:
// SQLite INTEGER is 64-bit (SQLInt8), Oracle NUMBER is not an integer domain
// (map it to a string field without checked integer metadata), and MySQL
// unsigned types map to the SQLUint* constants.
type SQLType struct {
	name   string
	kind   sqlKind
	bits   int
	maxLen int
	err    error
}

// Signed SQL integer domains. Names follow the common SQL/PostgreSQL spelling
// used in error messages.
var (
	SQLInt2 = SQLType{name: "int2", kind: sqlKindSigned, bits: 16}
	SQLInt4 = SQLType{name: "int4", kind: sqlKindSigned, bits: 32}
	SQLInt8 = SQLType{name: "int8", kind: sqlKindSigned, bits: 64}
)

// Unsigned SQL integer domains (MySQL tinyint/smallint/mediumint/int/bigint
// UNSIGNED).
var (
	SQLUint8  = SQLType{name: "uint8", kind: sqlKindUnsigned, bits: 8}
	SQLUint16 = SQLType{name: "uint16", kind: sqlKindUnsigned, bits: 16}
	SQLUint24 = SQLType{name: "uint24", kind: sqlKindUnsigned, bits: 24}
	SQLUint32 = SQLType{name: "uint32", kind: sqlKindUnsigned, bits: 32}
	SQLUint64 = SQLType{name: "uint64", kind: sqlKindUnsigned, bits: 64}
)

// SQLVarchar returns the VARCHAR(n) domain: a text value of at most n
// characters (runes for a string; raw bytes for []byte).
func SQLVarchar(n int) SQLType {
	if n <= 0 {
		return SQLType{err: fmt.Errorf("squill: SQLVarchar requires a positive length (got %d)", n)}
	}
	return SQLType{name: fmt.Sprintf("varchar(%d)", n), kind: sqlKindText, maxLen: n}
}

// SQLChar returns the CHAR(n) domain: a text value of at most n characters.
func SQLChar(n int) SQLType {
	if n <= 0 {
		return SQLType{err: fmt.Errorf("squill: SQLChar requires a positive length (got %d)", n)}
	}
	return SQLType{name: fmt.Sprintf("char(%d)", n), kind: sqlKindText, maxLen: n}
}

func (t SQLType) validate() error {
	switch {
	case t.err != nil:
		return t.err
	case t.kind == sqlKindNone || t.name == "":
		return errors.New("squill: SQLType is uninitialized; use SQLInt2/SQLInt4/SQLInt8, SQLUint*, SQLVarchar or SQLChar")
	case t.kind == sqlKindText && t.maxLen <= 0:
		return errors.New("squill: SQLType text domain requires a positive length")
	}
	return nil
}

// NewFieldChecked creates a typed column reference that also carries its SQL
// type domain:
//
//	retry := squill.NewFieldChecked[int64](tbl, "retry", squill.SQLInt4)
//	retry.Eq(5_000_000_000) // ToSQL: column "retry" (int4): value out of range for int4
//
// T may be wider than the column; the SQL type still checks the bound value.
// Validation runs at ToSQL on the typed paths that bind a value against the
// field: Eq/Ne/Gt/Gte/Lt/Lte, In/NotIn/InChunked, Between/NotBetween and
// IsDistinctFrom/IsNotDistinctFrom. Untyped positions (Values, Update.Set,
// Raw, Func results) have no column link and stay server-checked. An invalid
// SQLType fails closed at ToSQL.
//
// A table may be nil for an unqualified column.
func NewFieldChecked[T any](t *Table, name string, typ SQLType) Field[T] {
	if err := typ.validate(); err != nil {
		return NewValue[T](Err(err))
	}
	meta := typ
	return NewValue[T](columnNode{table: t, name: name, sqlType: &meta})
}

// checkedColumn returns the SQL type metadata and column name when e is a
// checked columnNode or a typed value wrapping one.
func checkedColumn(e Expr) (*SQLType, string) {
	switch x := e.(type) {
	case columnNode:
		if x.sqlType != nil {
			return x.sqlType, x.name
		}
	case exprNodeProvider:
		if col, ok := x.exprNode().(columnNode); ok && col.sqlType != nil {
			return col.sqlType, col.name
		}
	}
	return nil, ""
}

// checkedBindVal binds v after validating it against a checked column's domain
// (used by typed assignments, where the value is not inside a comparison node).
type checkedBindVal struct {
	meta   *SQLType
	column string
	v      any
}

func (b checkedBindVal) writeSQL(c *ctx) {
	if err := b.meta.check(b.v); err != nil {
		c.fail(fmt.Errorf("squill: column %q (%s): %w", b.column, b.meta.name, err))
		return
	}
	c.bind(b.v)
}

// bindValue returns the bind node for a typed value on this field: a checked
// column validates its SQL domain first; every other value binds as before.
func (v Value[T]) bindValue(x T) Expr {
	if col, ok := v.node.(columnNode); ok && col.sqlType != nil {
		return checkedBindVal{meta: col.sqlType, column: col.name, v: any(x)}
	}
	return bindVal{v: any(x)}
}

// validateCheckedMeta validates v against resolved checked-column metadata;
// it reports false and fails the render otherwise. Errors never include the
// bound value (only the column, SQL type, and counts/bounds).
func validateCheckedMeta(c *ctx, meta *SQLType, name string, v any) bool {
	if meta == nil {
		return true
	}
	if err := meta.check(v); err != nil {
		c.fail(fmt.Errorf("squill: column %q (%s): %w", name, meta.name, err))
		return false
	}
	return true
}

// validateCheckedValue resolves the column metadata and validates v.
func validateCheckedValue(c *ctx, columnExpr Expr, v any) bool {
	meta, name := checkedColumn(columnExpr)
	return validateCheckedMeta(c, meta, name, v)
}

func (t *SQLType) check(v any) error {
	switch t.kind {
	case sqlKindSigned, sqlKindUnsigned:
		return t.checkInteger(v)
	case sqlKindText:
		return t.checkText(v)
	default:
		return nil
	}
}

func (t *SQLType) checkInteger(v any) error {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		i := rv.Int()
		if t.kind == sqlKindUnsigned {
			if i < 0 {
				return t.outOfRange()
			}
			return t.checkUnsigned(uint64(i))
		}
		if t.bits < 64 {
			max := int64(1)<<(t.bits-1) - 1
			if i < -max-1 || i > max {
				return t.outOfRange()
			}
		}
		return nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		u := rv.Uint()
		if t.kind == sqlKindSigned {
			max := uint64(math.MaxInt64)
			if t.bits < 64 {
				max = uint64(int64(1)<<(t.bits-1) - 1)
			}
			if u > max {
				return t.outOfRange()
			}
			return nil
		}
		return t.checkUnsigned(u)
	default:
		if rv.IsValid() {
			return fmt.Errorf("value of type %T is not an integer", v)
		}
		return errors.New("value <nil> is not an integer; use IsNull for NULL")
	}
}

func (t *SQLType) checkUnsigned(u uint64) error {
	if t.bits < 64 && u > (uint64(1)<<t.bits)-1 {
		return t.outOfRange()
	}
	return nil
}

func (t *SQLType) checkText(v any) error {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.String:
		return t.checkLen(utf8.RuneCountInString(rv.String()))
	case reflect.Slice:
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return t.checkLen(utf8.RuneCount(rv.Bytes()))
		}
	}
	if rv.IsValid() {
		return fmt.Errorf("value of type %T is not text", v)
	}
	return errors.New("value <nil> is not text; use IsNull for NULL")
}

func (t *SQLType) checkLen(n int) error {
	if n > t.maxLen {
		return fmt.Errorf("value has %d characters, over %s", n, t.name)
	}
	return nil
}

func (t *SQLType) outOfRange() error {
	return fmt.Errorf("value out of range for %s", t.name)
}
