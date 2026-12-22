package sqlcorpus

import "slices"

// Dialect ids used by the corpus. They match catalog/constructs.json and
// features.go so the generated reports can join straight onto the catalog.
const (
	DialectPostgreSQL = "postgresql"
	DialectSQLite     = "sqlite"
	DialectMySQL      = "mysql"
)

// Source is one database engine's regression suite: where the SQL lives, how to
// address it over HTTP when no local checkout is available, and which files are
// worth reading.
//
// The file lists are curated rather than discovered: the suites contain
// thousands of files and most of them are about storage, crash recovery or the
// C API. The lists below are the DQL/DML/DDL files where the interesting syntax
// lives, and they are checked at harvest time - a missing file is a warning, not
// a hard failure, so an upstream reshuffle degrades instead of breaking.
type Source struct {
	// Dialect is one of the Dialect* ids.
	Dialect string
	// Suite is the stable short name used in corpus file names and reports.
	Suite string
	// Ref is the upstream git ref the snapshot was taken from.
	Ref string
	// Dir is the suite's SQL directory inside a local checkout.
	Dir string
	// BaseURL is used when no local checkout is configured.
	BaseURL string
	// License is recorded in every generated file header.
	License string
	// Files are file names relative to Dir.
	Files []string
}

// Sources is the registry, in report order. Keep it sorted by dialect.
var Sources = []Source{
	{
		Dialect: DialectPostgreSQL,
		Suite:   "postgresql-regress",
		Ref:     "master",
		Dir:     "src/test/regress/sql",
		BaseURL: "https://raw.githubusercontent.com/postgres/postgres/master/src/test/regress/sql/",
		License: "PostgreSQL License",
		Files: []string{
			"aggregates.sql",
			"alter_table.sql",
			"arrays.sql",
			"case.sql",
			"copy.sql",
			"create_index.sql",
			"create_table.sql",
			"create_view.sql",
			"delete.sql",
			"expressions.sql",
			"generated_stored.sql",
			"groupingsets.sql",
			"identity.sql",
			"insert.sql",
			"insert_conflict.sql",
			"join.sql",
			"json.sql",
			"jsonb.sql",
			"limit.sql",
			"lock.sql",
			"matview.sql",
			"merge.sql",
			"predicate.sql",
			"prepare.sql",
			"returning.sql",
			"rowtypes.sql",
			"select.sql",
			"select_distinct.sql",
			"select_distinct_on.sql",
			"select_having.sql",
			"select_implicit.sql",
			"select_into.sql",
			"select_views.sql",
			"subselect.sql",
			"transactions.sql",
			"tuples.sql",
			"union.sql",
			"update.sql",
			"window.sql",
			"with.sql",
		},
	},
	{
		Dialect: DialectSQLite,
		Suite:   "sqlite-test",
		Ref:     "master",
		Dir:     "test",
		BaseURL: "https://raw.githubusercontent.com/sqlite/sqlite/master/test/",
		License: "Public Domain",
		Files: []string{
			"join.test", "join2.test", "join3.test", "join4.test", "join5.test", "join6.test",
			"select1.test", "select2.test", "select3.test", "select4.test", "select5.test",
			"select6.test", "select7.test", "select8.test", "select9.test",
			"selectA.test", "selectB.test", "selectC.test", "selectD.test",
			"selectE.test", "selectF.test", "selectG.test", "selectH.test",
			"subquery.test", "subquery2.test", "subselect.test",
			"with1.test", "with2.test", "with3.test", "with4.test",
			"window1.test", "window2.test", "window3.test", "window4.test", "window5.test",
			"window6.test", "window7.test", "window8.test", "window9.test",
			"returning1.test", "rowvalue.test",
			"upsert1.test", "upsert2.test", "upsert3.test",
			"delete.test", "insert.test", "update.test", "limit.test",
		},
	},
	{
		Dialect: DialectMySQL,
		Suite:   "mysql-test",
		Ref:     "trunk",
		Dir:     "mysql-test/t",
		BaseURL: "https://raw.githubusercontent.com/mysql/mysql-server/trunk/mysql-test/t/",
		License: "GPL-2.0 (harvested locally for reference only; never committed)",
		Files: []string{
			"alter_table.test",
			"case.test",
			"create.test",
			"delete.test",
			"distinct.test",
			"func_date_add.test",
			"func_group.test",
			"func_in_all.test",
			"func_math.test",
			"func_op.test",
			"func_str.test",
			"func_time.test",
			"group_by.test",
			"having.test",
			"insert.test",
			"insert_select.test",
			"insert_update.test",
			"join.test",
			"join_nested.test",
			"join_outer.test",
			"limit.test",
			"lock.test",
			"multi_update.test",
			"null.test",
			"replace.test",
			"select_all.test",
			"subquery_all.test",
			"subquery_none.test",
			"union.test",
			"update.test",
			"window_functions.test",
			"windows.test",
		},
	},
}

// Dialects returns the dialect ids covered by Sources, in registry order.
func Dialects() []string {
	var out []string
	for _, s := range Sources {
		if !slices.Contains(out, s.Dialect) {
			out = append(out, s.Dialect)
		}
	}
	return out
}

// Suite returns the source registered under suite, or false.
func Suite(name string) (Source, bool) {
	for _, s := range Sources {
		if s.Suite == name {
			return s, true
		}
	}
	return Source{}, false
}

// selected returns the sources whose dialect is wanted. An empty filter keeps
// everything.
func selected(dialects []string) ([]Source, error) {
	if len(dialects) == 0 {
		return Sources, nil
	}
	for _, d := range dialects {
		if !slices.Contains(Dialects(), d) {
			return nil, &UnknownDialectError{Dialect: d, Known: Dialects()}
		}
	}
	var out []Source
	for _, s := range Sources {
		if slices.Contains(dialects, s.Dialect) {
			out = append(out, s)
		}
	}
	return out, nil
}

// UnknownDialectError reports a dialect filter that matches no source.
type UnknownDialectError struct {
	Dialect string
	Known   []string
}

func (e *UnknownDialectError) Error() string {
	return "unknown dialect " + quote(e.Dialect) + " (want one of " + joinComma(e.Known) + ")"
}

func quote(s string) string { return `"` + s + `"` }

func joinComma(list []string) string {
	out := ""
	for i, s := range list {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
