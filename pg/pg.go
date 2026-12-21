// Package pg provides dialect-bound query entry points for PostgreSQL.
package pg

import "github.com/denisaditya0/squill"

// Default is a query factory bound to squill.Postgres.
var Default = squill.New(squill.Postgres)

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
