package sqlcorpus

import (
	"regexp"
	"slices"
	"strings"
)

// detector maps a statement shape onto a catalog construct id. The patterns are
// deliberately textual: the corpus is a prioritisation aid, not a parser, and
// the ids are validated against catalog/constructs.json by the tests so the two
// cannot drift apart silently.
type detector struct {
	construct string
	re        *regexp.Regexp
}

var detectors = []detector{
	// SELECT shape.
	{"select.basic", regexp.MustCompile(`(?i)^SELECT\b`)},
	{"select.distinct", regexp.MustCompile(`(?i)^SELECT\s+DISTINCT\b`)},
	{"select.distinct_on", regexp.MustCompile(`(?i)\bDISTINCT\s+ON\s*\(`)},
	{"select.from.subquery", regexp.MustCompile(`(?i)\bFROM\s*\(\s*(SELECT|WITH)\b`)},
	{"select.join.inner", regexp.MustCompile(`(?i)\bJOIN\b`)},
	{"select.join.left", regexp.MustCompile(`(?i)\bLEFT\s+(OUTER\s+)?JOIN\b`)},
	{"select.join.right", regexp.MustCompile(`(?i)\bRIGHT\s+(OUTER\s+)?JOIN\b`)},
	{"select.join.full", regexp.MustCompile(`(?i)\bFULL\s+(OUTER\s+)?JOIN\b`)},
	{"select.join.cross", regexp.MustCompile(`(?i)\bCROSS\s+JOIN\b`)},
	{"select.lateral", regexp.MustCompile(`(?i)\bLATERAL\b`)},
	{"select.grouping_sets", regexp.MustCompile(`(?i)\bGROUPING\s+SETS\b`)},
	{"select.rollup", regexp.MustCompile(`(?i)\bROLLUP\s*\(`)},
	{"select.cube", regexp.MustCompile(`(?i)\bCUBE\s*\(`)},
	{"select.having", regexp.MustCompile(`(?i)\bHAVING\b`)},
	{"select.order_by", regexp.MustCompile(`(?i)\bORDER\s+BY\b`)},
	{"select.order_by.nulls", regexp.MustCompile(`(?i)\bNULLS\s+(FIRST|LAST)\b`)},
	{"select.limit", regexp.MustCompile(`(?i)\bLIMIT\s+\d`)},
	{"select.offset", regexp.MustCompile(`(?i)\bOFFSET\s+\d`)},
	{"select.into", regexp.MustCompile(`(?i)^SELECT\b.*\bINTO\s+[A-Za-z_]`)},
	{"select.fetch_with_ties", regexp.MustCompile(`(?i)\bWITH\s+TIES\b`)},
	{"select.locking.for_update", regexp.MustCompile(`(?i)\bFOR\s+(NO\s+KEY\s+)?UPDATE\b|\bFOR\s+(KEY\s+)?SHARE\b`)},
	{"select.locking.of", regexp.MustCompile(`(?i)\bFOR\s+(NO\s+KEY\s+)?UPDATE\s+OF\b`)},
	{"select.locking.no_key_update", regexp.MustCompile(`(?i)\bFOR\s+NO\s+KEY\s+UPDATE\b`)},
	{"select.locking.key_share", regexp.MustCompile(`(?i)\bFOR\s+KEY\s+SHARE\b`)},
	{"select.locking.skip_locked", regexp.MustCompile(`(?i)\bSKIP\s+LOCKED\b`)},
	{"select.locking.nowait", regexp.MustCompile(`(?i)\bNOWAIT\b`)},
	{"select.locking.wait", regexp.MustCompile(`(?i)\bWAIT\s+\d`)},

	// Set operations.
	{"setops.union", regexp.MustCompile(`(?i)\bUNION\b`)},
	{"setops.union_all", regexp.MustCompile(`(?i)\bUNION\s+ALL\b`)},
	{"setops.intersect", regexp.MustCompile(`(?i)\bINTERSECT\b`)},
	{"setops.except", regexp.MustCompile(`(?i)\bEXCEPT\b`)},
	{"setops.values_statement", regexp.MustCompile(`(?i)^VALUES\s*\(`)},

	// CTEs.
	{"cte.with", regexp.MustCompile(`(?i)^WITH\b`)},
	{"cte.with_recursive", regexp.MustCompile(`(?i)\bRECURSIVE\b`)},
	{"cte.materialized", regexp.MustCompile(`(?i)\bMATERIALIZED\b`)},
	{"cte.search", regexp.MustCompile(`(?i)\bSEARCH\s+(DEPTH|BREADTH)\s+FIRST\b`)},
	{"cte.cycle", regexp.MustCompile(`(?i)\bCYCLE\b`)},

	// Predicates.
	{"pred.quantified", regexp.MustCompile(`(?i)(=|<|>)\s*(ANY|ALL|SOME)\s*\(`)},
	{"pred.row_values", regexp.MustCompile(`(?i)\(\s*[A-Za-z_][\w.]*\s*,\s*[A-Za-z_][\w.]*\s*\)\s*(=|<>|!=|IN)\b`)},
	{"pred.is_distinct_from", regexp.MustCompile(`(?i)\bIS\s+(NOT\s+)?DISTINCT\s+FROM\b`)},
	{"pred.ilike", regexp.MustCompile(`(?i)\bILIKE\b`)},
	{"pred.like", regexp.MustCompile(`(?i)\bLIKE\b`)},
	{"pred.in", regexp.MustCompile(`(?i)\bIN\s*\(`)},
	{"pred.not_in", regexp.MustCompile(`(?i)\bNOT\s+IN\s*\(`)},
	{"pred.between", regexp.MustCompile(`(?i)\bBETWEEN\b`)},
	{"pred.exists", regexp.MustCompile(`(?i)\bEXISTS\s*\(`)},
	{"pred.is_null", regexp.MustCompile(`(?i)\bIS\s+(NOT\s+)?NULL\b`)},
	{"pred.is_true", regexp.MustCompile(`(?i)\bIS\s+(NOT\s+)?(TRUE|FALSE)\b`)},

	// Aggregates.
	{"agg.count", regexp.MustCompile(`(?i)\bCOUNT\s*\(`)},
	{"agg.count_distinct", regexp.MustCompile(`(?i)\bCOUNT\s*\(\s*DISTINCT\b`)},
	{"agg.sum", regexp.MustCompile(`(?i)\bSUM\s*\(`)},
	{"agg.avg", regexp.MustCompile(`(?i)\bAVG\s*\(`)},
	{"agg.min", regexp.MustCompile(`(?i)\bMIN\s*\(`)},
	{"agg.max", regexp.MustCompile(`(?i)\bMAX\s*\(`)},
	{"agg.string_agg", regexp.MustCompile(`(?i)\bSTRING_AGG\s*\(|\bGROUP_CONCAT\s*\(`)},
	{"agg.array_agg", regexp.MustCompile(`(?i)\bARRAY_AGG\s*\(`)},
	{"agg.json_agg", regexp.MustCompile(`(?i)\bJSONB?_AGG\s*\(`)},
	{"agg.bool", regexp.MustCompile(`(?i)\bBOOL_(AND|OR)\s*\(`)},
	{"agg.grouping", regexp.MustCompile(`(?i)\bGROUPING\s*\(`)},
	{"agg.percentile", regexp.MustCompile(`(?i)\bPERCENTILE_(CONT|DISC)\b`)},
	{"agg.filter", regexp.MustCompile(`(?i)\bFILTER\s*\(\s*WHERE\b`)},
	{"agg.within_group", regexp.MustCompile(`(?i)\bWITHIN\s+GROUP\b`)},
	{"agg.modifier.order_by", regexp.MustCompile(`(?i)(_AGG|GROUP_CONCAT)\s*\([^)]*\bORDER\s+BY\b`)},

	// Window functions.
	{"win.over", regexp.MustCompile(`(?i)\bOVER\s*\(`)},
	{"win.named", regexp.MustCompile(`(?i)\bWINDOW\s+[A-Za-z_]\w*\s+AS\s*\(`)},
	{"win.frame.rows", regexp.MustCompile(`(?i)\bROWS\s+(BETWEEN\b|UNBOUNDED\b|CURRENT\b|\d)`)},
	{"win.frame.range", regexp.MustCompile(`(?i)\bRANGE\s+BETWEEN\b`)},
	{"win.frame.groups", regexp.MustCompile(`(?i)\bGROUPS\s+BETWEEN\b`)},
	{"win.frame.range_interval", regexp.MustCompile(`(?i)\bRANGE\s+BETWEEN\b.*\bINTERVAL\b`)},
	{"win.frame.exclude", regexp.MustCompile(`(?i)\bEXCLUDE\s+(CURRENT\s+ROW|GROUP|TIES|NO\s+OTHERS)\b`)},
	{"win.nulls", regexp.MustCompile(`(?i)\b(IGNORE|RESPECT)\s+NULLS\b`)},
	{"win.fn.row_number", regexp.MustCompile(`(?i)\bROW_NUMBER\s*\(`)},
	{"win.fn.rank", regexp.MustCompile(`(?i)\bRANK\s*\(`)},
	{"win.fn.dense_rank", regexp.MustCompile(`(?i)\bDENSE_RANK\s*\(`)},
	{"win.fn.lead", regexp.MustCompile(`(?i)\bLEAD\s*\(`)},
	{"win.fn.lag", regexp.MustCompile(`(?i)\bLAG\s*\(`)},
	{"win.fn.first_value", regexp.MustCompile(`(?i)\bFIRST_VALUE\s*\(`)},
	{"win.fn.last_value", regexp.MustCompile(`(?i)\bLAST_VALUE\s*\(`)},
	{"win.fn.ntile", regexp.MustCompile(`(?i)\bNTILE\s*\(`)},

	// INSERT / UPDATE / DELETE.
	{"insert.basic", regexp.MustCompile(`(?i)^INSERT\b`)},
	{"insert.multi_row", regexp.MustCompile(`(?i)^INSERT\b.*\)\s*,\s*\(`)},
	{"insert.ignore", regexp.MustCompile(`(?i)^INSERT\s+IGNORE\b|\bINSERT\s+OR\s+IGNORE\b`)},
	{"insert.replace", regexp.MustCompile(`(?i)^REPLACE\b|\bINSERT\s+OR\s+REPLACE\b`)},
	{"insert.returning", regexp.MustCompile(`(?i)^INSERT\b.*\bRETURNING\b`)},
	{"insert.from_select", regexp.MustCompile(`(?i)^INSERT\b.*\bSELECT\b`)},
	{"insert.default_values", regexp.MustCompile(`(?i)\bDEFAULT\s+VALUES\b`)},
	{"insert.on_conflict", regexp.MustCompile(`(?i)\bON\s+CONFLICT\b`)},
	{"insert.on_duplicate_key", regexp.MustCompile(`(?i)\bON\s+DUPLICATE\s+KEY\b`)},
	{"insert.merge", regexp.MustCompile(`(?i)^MERGE\b`)},
	{"update.basic", regexp.MustCompile(`(?i)^UPDATE\b`)},
	{"update.from", regexp.MustCompile(`(?i)^UPDATE\b.*\bFROM\b`)},
	{"update.join", regexp.MustCompile(`(?i)^UPDATE\b.*\bJOIN\b`)},
	{"update.returning", regexp.MustCompile(`(?i)^UPDATE\b.*\bRETURNING\b`)},
	{"delete.basic", regexp.MustCompile(`(?i)^DELETE\b`)},
	{"delete.using", regexp.MustCompile(`(?i)^DELETE\b.*\bUSING\b`)},
	{"delete.returning", regexp.MustCompile(`(?i)^DELETE\b.*\bRETURNING\b`)},

	// DDL.
	{"ddl.create_table", regexp.MustCompile(`(?i)^CREATE\s+(TEMP\w*\s+)?TABLE\b`)},
	{"ddl.create_table_as", regexp.MustCompile(`(?i)^CREATE\s+(TEMP\w*\s+)?TABLE\b.*\bAS\s+(SELECT|WITH)\b`)},
	{"ddl.temporary_table", regexp.MustCompile(`(?i)^CREATE\s+(TEMP|TEMPORARY)\b`)},
	{"ddl.identity_columns", regexp.MustCompile(`(?i)\bGENERATED\s+(ALWAYS|BY\s+DEFAULT)\s+AS\s+IDENTITY\b`)},
	{"ddl.generated_column", regexp.MustCompile(`(?i)\bGENERATED\s+ALWAYS\s+AS\s*\(`)},
	{"ddl.create_table.named_constraints", regexp.MustCompile(`(?i)\bCONSTRAINT\s+[A-Za-z_]\w*\s+(PRIMARY\s+KEY|UNIQUE|FOREIGN\s+KEY|CHECK|EXCLUDE)\b`)},
	{"ddl.create_index", regexp.MustCompile(`(?i)^CREATE\s+(UNIQUE\s+)?INDEX\b`)},
	{"ddl.index_include", regexp.MustCompile(`(?i)\bINCLUDE\s*\(`)},
	{"ddl.index_methods", regexp.MustCompile(`(?i)\bUSING\s+(BTREE|HASH|GIST|GIN|SPGIST|BRIN)\b|^CREATE\s+(UNIQUE\s+)?INDEX\s+CONCURRENTLY\b`)},
	{"ddl.drop_index", regexp.MustCompile(`(?i)^DROP\s+INDEX\b`)},
	{"ddl.alter_table", regexp.MustCompile(`(?i)^ALTER\s+TABLE\b`)},
	{"ddl.drop_table", regexp.MustCompile(`(?i)^DROP\s+TABLE\b`)},
	{"ddl.drop_table.cascade", regexp.MustCompile(`(?i)^DROP\s+TABLE\b.*\bCASCADE\b`)},
	{"ddl.truncate", regexp.MustCompile(`(?i)^TRUNCATE\b`)},
	{"ddl.create_view", regexp.MustCompile(`(?i)^CREATE\s+(OR\s+REPLACE\s+)?(TEMP\w*\s+)?VIEW\b`)},
	{"ddl.view_check_option", regexp.MustCompile(`(?i)\bWITH\s+(CASCADED\s+|LOCAL\s+)?CHECK\s+OPTION\b`)},
	{"ddl.drop_view", regexp.MustCompile(`(?i)^DROP\s+VIEW\b`)},
	{"ddl.create_sequence", regexp.MustCompile(`(?i)^CREATE\s+SEQUENCE\b`)},
	{"ddl.drop_sequence", regexp.MustCompile(`(?i)^DROP\s+SEQUENCE\b`)},
	{"ddl.sequence_values", regexp.MustCompile(`(?i)\b(NEXTVAL|CURRVAL)\s*\(`)},
	{"ddl.schema", regexp.MustCompile(`(?i)^(CREATE|DROP)\s+SCHEMA\b`)},

	// Expressions and types.
	{"expr.extract", regexp.MustCompile(`(?i)\bEXTRACT\s*\(`)},
	{"expr.cast", regexp.MustCompile(`(?i)::\s*[A-Za-z_]|\bCAST\s*\(`)},
	{"expr.case", regexp.MustCompile(`(?i)\bCASE\b`)},
	{"expr.collate", regexp.MustCompile(`(?i)\bCOLLATE\b`)},
	{"expr.at_time_zone", regexp.MustCompile(`(?i)\bAT\s+TIME\s+ZONE\b`)},
	{"expr.interval_literal", regexp.MustCompile(`(?i)\bINTERVAL\s+'`)},
	{"expr.array_subscript", regexp.MustCompile(`(?i)\b[A-Za-z_]\w*\s*\[\s*\d+\s*\]`)},
	{"expr.bitwise", regexp.MustCompile(`(<<|>>)`)},
}

// detect returns the catalog constructs a normalized statement exercises, in
// detector order and without duplicates.
func detect(stmt string) []string {
	var out []string
	for _, d := range detectors {
		if slices.Contains(out, d.construct) {
			continue
		}
		if d.re.MatchString(stmt) {
			out = append(out, d.construct)
		}
	}
	return out
}

// Finding is the corpus evidence for one construct.
type Finding struct {
	Construct string
	Counts    map[string]int      // dialect -> statements
	Samples   map[string][]string // dialect -> up to maxSamples statements
}

const maxSamples = 3

func (f *Finding) add(dialect, stmt string) {
	f.Counts[dialect]++
	s := f.Samples[dialect]
	if len(s) >= maxSamples || slices.Contains(s, stmt) {
		return
	}
	f.Samples[dialect] = append(s, stmt)
}

// total is the number of statements across all dialects.
func (f *Finding) total() int {
	n := 0
	for _, c := range f.Counts {
		n += c
	}
	return n
}

// dialects returns the dialect ids with at least one statement, sorted.
func (f *Finding) dialects() []string {
	out := make([]string, 0, len(f.Counts))
	for d, c := range f.Counts {
		if c > 0 {
			out = append(out, d)
		}
	}
	slices.Sort(out)
	return out
}

// Findings collects one Finding per construct.
type Findings struct {
	byID       map[string]*Finding
	classified int
}

func newFindings() *Findings {
	return &Findings{byID: make(map[string]*Finding)}
}

func (f *Findings) add(dialect, stmt string, ids []string) {
	if len(ids) > 0 {
		f.classified++
	}
	for _, id := range ids {
		fd := f.byID[id]
		if fd == nil {
			fd = &Finding{Construct: id, Counts: map[string]int{}, Samples: map[string][]string{}}
			f.byID[id] = fd
		}
		fd.add(dialect, stmt)
	}
}

func (f *Findings) get(id string) *Finding { return f.byID[id] }

// sorted returns every finding ordered by descending statement count, then id.
func (f *Findings) sorted() []*Finding {
	out := make([]*Finding, 0, len(f.byID))
	for _, fd := range f.byID {
		out = append(out, fd)
	}
	slices.SortFunc(out, func(a, b *Finding) int {
		if a.total() != b.total() {
			return b.total() - a.total()
		}
		return strings.Compare(a.Construct, b.Construct)
	})
	return out
}

// ids returns the constructs with evidence, sorted by id.
func (f *Findings) ids() []string {
	out := make([]string, 0, len(f.byID))
	for id := range f.byID {
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}
