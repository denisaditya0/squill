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

	FeatureFilterClause      Feature = "aggregate FILTER (WHERE ...)"
	FeatureAggOrderBy        Feature = "ORDER BY inside aggregate"
	FeatureWithinGroup       Feature = "WITHIN GROUP (ORDER BY ...)"
	FeatureWindow            Feature = "window functions (OVER)"
	FeatureWindowFrameGroups Feature = "GROUPS window frame"

	FeatureIdentity          Feature = "IDENTITY / AUTO_INCREMENT columns"
	FeatureCreateIfNotExists Feature = "CREATE TABLE IF NOT EXISTS"
	FeatureBoolLiteral       Feature = "boolean literals"

	FeatureUpsert          Feature = "upsert (ON CONFLICT / ON DUPLICATE KEY / MERGE)"
	FeatureUpsertDoNothing Feature = "upsert DO NOTHING"
	FeatureMultiRowInsert  Feature = "multi-row INSERT VALUES (...), (...)"

	FeatureIsDistinctFrom  Feature = "IS DISTINCT FROM"
	FeatureIsTrue          Feature = "IS TRUE / IS FALSE"
	FeatureDropIfExists    Feature = "DROP TABLE IF EXISTS"
	FeatureTruncate        Feature = "TRUNCATE TABLE"
	FeatureDefaultValues   Feature = "INSERT DEFAULT VALUES"
	FeatureUpdateFrom      Feature = "UPDATE ... FROM"
	FeatureDeleteUsing     Feature = "DELETE ... USING"
	FeatureCTEMaterialized Feature = "CTE MATERIALIZED hint"
	FeatureDistinctOn      Feature = "DISTINCT ON"
	FeatureForUpdate       Feature = "SELECT ... FOR UPDATE"
	FeatureForShare        Feature = "SELECT ... FOR SHARE"
	FeatureSkipLocked      Feature = "SKIP LOCKED"
	FeatureNoWait          Feature = "NOWAIT"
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
	FeatureFilterClause,
	FeatureAggOrderBy,
	FeatureWithinGroup,
	FeatureWindow,
	FeatureWindowFrameGroups,
	FeatureIdentity,
	FeatureCreateIfNotExists,
	FeatureBoolLiteral,
	FeatureUpsert,
	FeatureUpsertDoNothing,
	FeatureMultiRowInsert,
	FeatureIsDistinctFrom,
	FeatureIsTrue,
	FeatureDropIfExists,
	FeatureTruncate,
	FeatureDefaultValues,
	FeatureUpdateFrom,
	FeatureDeleteUsing,
	FeatureCTEMaterialized,
	FeatureDistinctOn,
	FeatureForUpdate,
	FeatureForShare,
	FeatureSkipLocked,
	FeatureNoWait,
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
		FeatureILike:             SupportNative,
		FeatureReturning:         SupportNative,
		FeatureNullsOrdering:     SupportNative,
		FeatureRightJoin:         SupportNative,
		FeatureFullJoin:          SupportNative,
		FeatureTableAliasAS:      SupportNative,
		FeatureRecursiveKW:       SupportNative,
		FeatureFilterClause:      SupportNative,
		FeatureAggOrderBy:        SupportNative,
		FeatureWithinGroup:       SupportNative,
		FeatureWindow:            SupportNative,
		FeatureWindowFrameGroups: SupportNative,
		FeatureIdentity:          SupportNative,
		FeatureCreateIfNotExists: SupportNative,
		FeatureBoolLiteral:       SupportNative,
		FeatureUpsert:            SupportNative,
		FeatureUpsertDoNothing:   SupportNative,
		FeatureMultiRowInsert:    SupportNative,
		FeatureIsDistinctFrom:    SupportNative,
		FeatureIsTrue:            SupportNative,
		FeatureDropIfExists:      SupportNative,
		FeatureTruncate:          SupportNative,
		FeatureDefaultValues:     SupportNative,
		FeatureUpdateFrom:        SupportNative,
		FeatureDeleteUsing:       SupportNative,
		FeatureCTEMaterialized:   SupportNative,
		FeatureDistinctOn:        SupportNative,
		FeatureForUpdate:         SupportNative,
		FeatureForShare:          SupportNative,
		FeatureSkipLocked:        SupportNative,
		FeatureNoWait:            SupportNative,
	},
	idMySQL: {
		FeatureILike:             SupportEmulated,
		FeatureReturning:         SupportNone,
		FeatureNullsOrdering:     SupportEmulated,
		FeatureRightJoin:         SupportNative,
		FeatureFullJoin:          SupportNone,
		FeatureTableAliasAS:      SupportNative,
		FeatureRecursiveKW:       SupportNative,
		FeatureFilterClause:      SupportEmulated,
		FeatureAggOrderBy:        SupportNone,
		FeatureWithinGroup:       SupportNone,
		FeatureWindow:            SupportNative,
		FeatureWindowFrameGroups: SupportNone,
		FeatureIdentity:          SupportNative,
		FeatureCreateIfNotExists: SupportNative,
		FeatureBoolLiteral:       SupportNative,
		FeatureUpsert:            SupportNative,
		FeatureUpsertDoNothing:   SupportNone,
		FeatureMultiRowInsert:    SupportNative,
		FeatureIsDistinctFrom:    SupportEmulated,
		FeatureIsTrue:            SupportNative,
		FeatureDropIfExists:      SupportNative,
		FeatureTruncate:          SupportNative,
		FeatureDefaultValues:     SupportEmulated,
		FeatureUpdateFrom:        SupportNone,
		FeatureDeleteUsing:       SupportNone,
		FeatureCTEMaterialized:   SupportNone,
		FeatureDistinctOn:        SupportNone,
		FeatureForUpdate:         SupportNative,
		FeatureForShare:          SupportNative,
		FeatureSkipLocked:        SupportNative,
		FeatureNoWait:            SupportNative,
	},
	idSQLite: {
		FeatureILike:             SupportEmulated,
		FeatureReturning:         SupportNative,
		FeatureNullsOrdering:     SupportNative,
		FeatureRightJoin:         SupportNative,
		FeatureFullJoin:          SupportNative,
		FeatureTableAliasAS:      SupportNative,
		FeatureRecursiveKW:       SupportNative,
		FeatureFilterClause:      SupportNative,
		FeatureAggOrderBy:        SupportNative,
		FeatureWithinGroup:       SupportNone,
		FeatureWindow:            SupportNative,
		FeatureWindowFrameGroups: SupportNative,
		FeatureIdentity:          SupportEmulated,
		FeatureCreateIfNotExists: SupportNative,
		FeatureBoolLiteral:       SupportNative,
		FeatureUpsert:            SupportNative,
		FeatureUpsertDoNothing:   SupportNative,
		FeatureMultiRowInsert:    SupportNative,
		FeatureIsDistinctFrom:    SupportNative,
		FeatureIsTrue:            SupportNative,
		FeatureDropIfExists:      SupportNative,
		FeatureTruncate:          SupportNone,
		FeatureDefaultValues:     SupportNative,
		FeatureUpdateFrom:        SupportNative,
		FeatureDeleteUsing:       SupportNone,
		FeatureCTEMaterialized:   SupportNative,
		FeatureDistinctOn:        SupportNone,
		FeatureForUpdate:         SupportNone,
		FeatureForShare:          SupportNone,
		FeatureSkipLocked:        SupportNone,
		FeatureNoWait:            SupportNone,
	},
	idOracle12: {
		FeatureILike:             SupportEmulated,
		FeatureReturning:         SupportNone,
		FeatureNullsOrdering:     SupportNative,
		FeatureRightJoin:         SupportNative,
		FeatureFullJoin:          SupportNative,
		FeatureTableAliasAS:      SupportEmulated,
		FeatureRecursiveKW:       SupportEmulated,
		FeatureFilterClause:      SupportEmulated,
		FeatureAggOrderBy:        SupportNone,
		FeatureWithinGroup:       SupportNative,
		FeatureWindow:            SupportNative,
		FeatureWindowFrameGroups: SupportNone,
		FeatureIdentity:          SupportNative,
		FeatureCreateIfNotExists: SupportNone,
		FeatureBoolLiteral:       SupportEmulated,
		FeatureUpsert:            SupportEmulated,
		FeatureUpsertDoNothing:   SupportNone,
		FeatureMultiRowInsert:    SupportEmulated,
		FeatureIsDistinctFrom:    SupportEmulated,
		FeatureIsTrue:            SupportEmulated,
		FeatureDropIfExists:      SupportNone,
		FeatureTruncate:          SupportNative,
		FeatureDefaultValues:     SupportNone,
		FeatureUpdateFrom:        SupportNone,
		FeatureDeleteUsing:       SupportNone,
		FeatureCTEMaterialized:   SupportNone,
		FeatureDistinctOn:        SupportNone,
		FeatureForUpdate:         SupportNative,
		FeatureForShare:          SupportNone,
		FeatureSkipLocked:        SupportNative,
		FeatureNoWait:            SupportNative,
	},
	idOracle11: {
		FeatureILike:             SupportEmulated,
		FeatureReturning:         SupportNone,
		FeatureNullsOrdering:     SupportNative,
		FeatureRightJoin:         SupportNative,
		FeatureFullJoin:          SupportNative,
		FeatureTableAliasAS:      SupportEmulated,
		FeatureRecursiveKW:       SupportEmulated,
		FeatureFilterClause:      SupportEmulated,
		FeatureAggOrderBy:        SupportNone,
		FeatureWithinGroup:       SupportNative,
		FeatureWindow:            SupportNative,
		FeatureWindowFrameGroups: SupportNone,
		FeatureIdentity:          SupportNone,
		FeatureCreateIfNotExists: SupportNone,
		FeatureBoolLiteral:       SupportEmulated,
		FeatureUpsert:            SupportEmulated,
		FeatureUpsertDoNothing:   SupportNone,
		FeatureMultiRowInsert:    SupportEmulated,
		FeatureIsDistinctFrom:    SupportEmulated,
		FeatureIsTrue:            SupportEmulated,
		FeatureDropIfExists:      SupportNone,
		FeatureTruncate:          SupportNative,
		FeatureDefaultValues:     SupportNone,
		FeatureUpdateFrom:        SupportNone,
		FeatureDeleteUsing:       SupportNone,
		FeatureCTEMaterialized:   SupportNone,
		FeatureDistinctOn:        SupportNone,
		FeatureForUpdate:         SupportNative,
		FeatureForShare:          SupportNone,
		FeatureSkipLocked:        SupportNative,
		FeatureNoWait:            SupportNative,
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
