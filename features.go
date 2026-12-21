package squill

import "strings"

// Feature identifies a SQL capability that may vary between dialects.
type Feature string

const (
	FeatureILike         Feature = "ILIKE"
	FeatureReturning     Feature = "RETURNING"
	FeatureNullsOrdering Feature = "NULLS FIRST/LAST"
	FeatureRightJoin     Feature = "RIGHT JOIN"
	FeatureFullJoin      Feature = "FULL OUTER JOIN"
	FeatureTableAliasAS  Feature = "AS for table aliases"
	FeatureRecursiveKW   Feature = "RECURSIVE keyword"
)

// AllFeatures lists every Feature in stable order for docs and matrices.
var AllFeatures = []Feature{
	FeatureILike,
	FeatureReturning,
	FeatureNullsOrdering,
	FeatureRightJoin,
	FeatureFullJoin,
	FeatureTableAliasAS,
	FeatureRecursiveKW,
}

// SupportLevel says how a dialect handles a Feature.
type SupportLevel int

const (
	// SupportNone: using the feature returns *UnsupportedError.
	SupportNone SupportLevel = iota
	// SupportEmulated: squill rewrites the feature into equivalent SQL.
	SupportEmulated
	// SupportNative: squill emits the feature as-is.
	SupportNative
)

func (s SupportLevel) String() string {
	switch s {
	case SupportNative:
		return "native"
	case SupportEmulated:
		return "emulated"
	default:
		return "unsupported"
	}
}

type dialectID string

const (
	idPostgres dialectID = "postgresql"
	idMySQL    dialectID = "mysql"
	idSQLite   dialectID = "sqlite"
	idOracle12 dialectID = "oracle12"
	idOracle11 dialectID = "oracle11"
)

// featureSupport is the single source of truth for built-in dialect
// capabilities. "Emulated" features work via a deterministic rewrite in the
// relevant node; "unsupported" ones return *UnsupportedError.
//
// Every built-in dialect must declare every Feature in AllFeatures. A test
// enforces completeness and that node behavior matches this matrix; README's
// generated matrix is checked against it too.
var featureSupport = map[dialectID]map[Feature]SupportLevel{
	idPostgres: {
		FeatureILike:         SupportNative,
		FeatureReturning:     SupportNative,
		FeatureNullsOrdering: SupportNative,
		FeatureRightJoin:     SupportNative,
		FeatureFullJoin:      SupportNative,
		FeatureTableAliasAS:  SupportNative,
		FeatureRecursiveKW:   SupportNative,
	},
	idMySQL: {
		FeatureILike:         SupportEmulated,
		FeatureReturning:     SupportNone,
		FeatureNullsOrdering: SupportEmulated,
		FeatureRightJoin:     SupportNative,
		FeatureFullJoin:      SupportNone,
		FeatureTableAliasAS:  SupportNative,
		FeatureRecursiveKW:   SupportNative,
	},
	idSQLite: {
		FeatureILike:         SupportEmulated,
		FeatureReturning:     SupportNative,
		FeatureNullsOrdering: SupportNative,
		FeatureRightJoin:     SupportNative,
		FeatureFullJoin:      SupportNative,
		FeatureTableAliasAS:  SupportNative,
		FeatureRecursiveKW:   SupportNative,
	},
	idOracle12: {
		FeatureILike:         SupportEmulated,
		FeatureReturning:     SupportNone,
		FeatureNullsOrdering: SupportNative,
		FeatureRightJoin:     SupportNative,
		FeatureFullJoin:      SupportNative,
		FeatureTableAliasAS:  SupportEmulated,
		FeatureRecursiveKW:   SupportEmulated,
	},
	idOracle11: {
		FeatureILike:         SupportEmulated,
		FeatureReturning:     SupportNone,
		FeatureNullsOrdering: SupportNative,
		FeatureRightJoin:     SupportNative,
		FeatureFullJoin:      SupportNative,
		FeatureTableAliasAS:  SupportEmulated,
		FeatureRecursiveKW:   SupportEmulated,
	},
}

// BuiltinDialects returns the built-in dialects in support-matrix order.
func BuiltinDialects() []Dialect {
	return []Dialect{Postgres, MySQL, SQLite, Oracle12, Oracle11}
}

// DialectSupport is one row of the capability matrix.
type DialectSupport struct {
	Dialect  string
	Features map[Feature]SupportLevel
}

// SupportMatrix returns, for every built-in dialect, the support level of
// every feature in AllFeatures. This is the programmatic view of the single
// source of truth in featureSupport.
func SupportMatrix() []DialectSupport {
	builtins := BuiltinDialects()
	out := make([]DialectSupport, 0, len(builtins))
	for _, d := range builtins {
		levels := make(map[Feature]SupportLevel, len(AllFeatures))
		for _, f := range AllFeatures {
			levels[f] = d.Support(f)
		}
		out = append(out, DialectSupport{Dialect: d.Name(), Features: levels})
	}
	return out
}

// SupportMatrixMarkdown renders the capability matrix as a Markdown table
// (header + one row per Feature) for docs and READMEs.
func SupportMatrixMarkdown() string {
	builtins := BuiltinDialects()
	var b strings.Builder
	b.WriteString("| Feature |")
	for _, d := range builtins {
		b.WriteString(" " + d.Name() + " |")
	}
	b.WriteString("\n|---|")
	for range builtins {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	for _, f := range AllFeatures {
		b.WriteString("| " + string(f) + " |")
		for _, d := range builtins {
			b.WriteString(" " + d.Support(f).String() + " |")
		}
		b.WriteString("\n")
	}
	return b.String()
}
