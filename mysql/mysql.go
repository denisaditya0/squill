// Package mysql provides dialect-bound query entry points for MySQL.
//
// MySQL notes: identifiers are backtick-quoted, placeholders are ?, ILIKE is
// emulated with LOWER(...) LIKE LOWER(...), NULLS FIRST/LAST is emulated with a
// leading boolean sort key, and RETURNING is rejected with *squill.UnsupportedError.
package mysql

import "github.com/denisaditya0/squill"

// Default is a query factory bound to squill.MySQL.
var Default = squill.New(squill.MySQL)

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
