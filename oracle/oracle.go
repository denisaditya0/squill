// Package oracle provides dialect-bound query entry points for Oracle.
//
// Two versions are exposed because pagination differs:
//
//   - Default / V12: Oracle 12c+ using OFFSET n ROWS FETCH NEXT m ROWS ONLY
//   - V11: Oracle 11g using nested ROWNUM emulation
//
// Both quote identifiers with double quotes, use :1/:2 placeholders, omit the
// RECURSIVE keyword and do not support AS for table aliases.
package oracle

import "github.com/denisaditya0/squill"

var (
	// Default targets Oracle 12c and newer.
	Default = squill.New(squill.Oracle12)
	// V12 is an alias for Default.
	V12 = Default
	// V11 targets Oracle 11g (ROWNUM pagination).
	V11 = squill.New(squill.Oracle11)
)

func Select(cols ...any) *squill.SelectBuilder             { return Default.Select(cols...) }
func SelectFrom(t any) *squill.SelectBuilder               { return Default.SelectFrom(t) }
func InsertInto(t any) *squill.InsertBuilder               { return Default.InsertInto(t) }
func Update(t any) *squill.UpdateBuilder                   { return Default.Update(t) }
func DeleteFrom(t any) *squill.DeleteBuilder               { return Default.DeleteFrom(t) }
func Union(first any, rest ...any) *squill.UnionBuilder    { return Default.Union(first, rest...) }
func UnionAll(first any, rest ...any) *squill.UnionBuilder { return Default.UnionAll(first, rest...) }
func With(name string, q any) *squill.CTE                  { return Default.With(name, q) }
func WithRecursive(name string, q any) *squill.CTE         { return Default.WithRecursive(name, q) }
func RawSQL(query string, args ...any) squill.Statement {
	return Default.RawSQL(query, args...)
}
func CreateTable(table string) *squill.CreateTableBuilder {
	return Default.CreateTable(table)
}
