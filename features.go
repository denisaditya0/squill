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

	FeatureFilterClause        Feature = "aggregate FILTER (WHERE ...)"
	FeatureAggOrderBy          Feature = "ORDER BY inside aggregate"
	FeatureWithinGroup         Feature = "WITHIN GROUP (ORDER BY ...)"
	FeatureWindow              Feature = "window functions (OVER)"
	FeatureWindowFrameGroups   Feature = "GROUPS window frame"
	FeatureNamedWindow         Feature = "named WINDOW clause"
	FeatureWindowFrameExclude  Feature = "window frame EXCLUDE"
	FeatureIgnoreNulls         Feature = "IGNORE/RESPECT NULLS (window functions)"
	FeatureWindowRangeInterval Feature = "RANGE frame with INTERVAL bounds"
	FeatureArrayAgg            Feature = "ARRAY_AGG"
	FeatureJSONAgg             Feature = "JSON aggregation (JSON_AGG / JSON_ARRAYAGG)"
	FeatureBoolAgg             Feature = "BOOL_AND / BOOL_OR"
	FeatureGrouping            Feature = "GROUPING()"

	FeatureCollate           Feature = "COLLATE"
	FeatureAtTimeZone        Feature = "AT TIME ZONE"
	FeatureExtract           Feature = "EXTRACT(field FROM ...)"
	FeatureIntervalLiteral   Feature = "INTERVAL value literals"
	FeatureBitwise           Feature = "bitwise operators (& | ~ << >>)"
	FeatureBitwiseXor        Feature = "bitwise XOR"
	FeatureUpsertTargetWhere Feature = "ON CONFLICT ... WHERE (partial index predicate)"

	FeatureAlterColumnType       Feature = "ALTER COLUMN type"
	FeatureAlterColumnDefault    Feature = "ALTER COLUMN SET/DROP DEFAULT"
	FeatureAlterColumnNotNull    Feature = "ALTER COLUMN SET/DROP NOT NULL"
	FeatureAlterAddConstraint    Feature = "ALTER TABLE ADD CONSTRAINT"
	FeatureAlterDropConstraint   Feature = "ALTER TABLE DROP CONSTRAINT"
	FeatureAlterRenameTable      Feature = "ALTER TABLE RENAME TO"
	FeatureCreateViewOrReplace   Feature = "CREATE OR REPLACE VIEW"
	FeatureCreateViewIfNotExists Feature = "CREATE VIEW IF NOT EXISTS"
	FeatureDropViewIfExists      Feature = "DROP VIEW IF EXISTS"
	FeatureCreateSequence        Feature = "CREATE SEQUENCE"
	FeatureDropSequence          Feature = "DROP SEQUENCE"
	FeatureDropSequenceIfExists  Feature = "DROP SEQUENCE IF EXISTS"
	FeatureCreateTableAsSelect   Feature = "CREATE TABLE AS SELECT"
	FeatureCreateTemporaryTable  Feature = "CREATE TEMPORARY TABLE"
	FeatureGeneratedColumn       Feature = "generated columns"
	FeatureIndexExpression       Feature = "expression indexes"
	FeatureIndexDesc             Feature = "DESC index columns"
	FeatureIndexInclude          Feature = "index INCLUDE columns"
	FeatureInsertIgnore          Feature = "INSERT IGNORE"
	FeatureReplaceInto           Feature = "REPLACE INTO"

	FeatureAlterAddColumnIfNotExists Feature = "ALTER TABLE ADD COLUMN IF NOT EXISTS"
	FeatureDropColumnIfExists        Feature = "ALTER TABLE DROP COLUMN IF EXISTS"
	FeatureDropTableCascade          Feature = "DROP TABLE CASCADE"
	FeatureSequenceValues            Feature = "NEXTVAL / CURRVAL"
	FeatureIndexUsing                Feature = "index USING method"
	FeatureIndexConcurrently         Feature = "CREATE INDEX CONCURRENTLY"
	FeatureViewCheckOption           Feature = "WITH CHECK OPTION"
	FeatureCreateSchema              Feature = "CREATE SCHEMA"
	FeatureCreateSchemaIfNotExists   Feature = "CREATE SCHEMA IF NOT EXISTS"
	FeatureDropSchema                Feature = "DROP SCHEMA"
	FeatureDropSchemaIfExists        Feature = "DROP SCHEMA IF EXISTS"
	FeatureDropSchemaCascade         Feature = "DROP SCHEMA CASCADE"
	FeatureCTESearch                 Feature = "CTE SEARCH FIRST BY"
	FeatureCTECycle                  Feature = "CTE CYCLE"
	FeatureCTECycleUsing             Feature = "CTE CYCLE ... USING (PostgreSQL)"
	FeatureSelectInto                Feature = "SELECT ... INTO"

	FeatureIdentity          Feature = "IDENTITY / AUTO_INCREMENT columns"
	FeatureCreateIfNotExists Feature = "CREATE TABLE IF NOT EXISTS"
	FeatureBoolLiteral       Feature = "boolean literals"

	FeatureUpsert             Feature = "upsert (ON CONFLICT / ON DUPLICATE KEY / MERGE)"
	FeatureUpsertDoNothing    Feature = "upsert DO NOTHING"
	FeatureUpsertUpdateWhere  Feature = "upsert DO UPDATE ... WHERE"
	FeatureUpsertOnConstraint Feature = "upsert ON CONSTRAINT target"
	FeatureMultiRowInsert     Feature = "multi-row INSERT VALUES (...), (...)"

	FeatureIsDistinctFrom           Feature = "IS DISTINCT FROM"
	FeatureIsTrue                   Feature = "IS TRUE / IS FALSE"
	FeatureIsUnknown                Feature = "IS UNKNOWN"
	FeatureRegexMatch               Feature = "regular expression match (~ / REGEXP_LIKE)"
	FeatureDropIfExists             Feature = "DROP TABLE IF EXISTS"
	FeatureTruncate                 Feature = "TRUNCATE TABLE"
	FeatureCreateIndexIfNotExists   Feature = "CREATE INDEX IF NOT EXISTS"
	FeaturePartialIndex             Feature = "partial index (WHERE)"
	FeatureDropIndexIfExists        Feature = "DROP INDEX IF EXISTS"
	FeatureForeignKeyImplicitTarget Feature = "FOREIGN KEY implicit target (omit referenced columns)"
	FeatureForeignKeyOnUpdate       Feature = "FOREIGN KEY ON UPDATE"
	FeatureForeignKeyDeleteExtended Feature = "FOREIGN KEY ON DELETE RESTRICT/SET DEFAULT/NO ACTION"
	FeatureDefaultValues            Feature = "INSERT DEFAULT VALUES"
	FeatureUpdateFrom               Feature = "UPDATE ... FROM"
	FeatureDeleteUsing              Feature = "DELETE ... USING"
	FeatureCTEMaterialized          Feature = "CTE MATERIALIZED hint"
	FeatureDistinctOn               Feature = "DISTINCT ON"
	FeatureForUpdate                Feature = "SELECT ... FOR UPDATE"
	FeatureForShare                 Feature = "SELECT ... FOR SHARE"
	FeatureSkipLocked               Feature = "SKIP LOCKED"
	FeatureNoWait                   Feature = "NOWAIT"
	FeatureForNoKeyUpdate           Feature = "FOR NO KEY UPDATE"
	FeatureForKeyShare              Feature = "FOR KEY SHARE"
	FeatureLockOf                   Feature = "FOR UPDATE OF"
	FeatureLockWait                 Feature = "FOR UPDATE WAIT n"
	FeatureFetchWithTies            Feature = "FETCH FIRST ... WITH TIES"
	// FeatureOffsetOnly is OFFSET without LIMIT (Offset(n) with no Limit()).
	// Dialects without a bare OFFSET form emulate it in the paginate hook:
	// MySQL pins LIMIT to the max uint64, SQLite to -1, Oracle 11g wraps the
	// statement in a ROWNUM subquery. SupportNone fails closed at ToSQL
	// instead of emitting an OFFSET the server rejects.
	FeatureOffsetOnly Feature = "OFFSET without LIMIT"

	FeatureRollup                Feature = "GROUP BY ROLLUP"
	FeatureCube                  Feature = "GROUP BY CUBE"
	FeatureGroupingSets          Feature = "GROUP BY GROUPING SETS"
	FeatureLateral               Feature = "LATERAL derived table"
	FeatureUpdateJoin            Feature = "UPDATE ... JOIN"
	FeatureParenthesizedSetOps   Feature = "parenthesized set-op branches"
	FeatureSetOpAll              Feature = "INTERSECT ALL / EXCEPT ALL"
	FeatureExcept                Feature = "EXCEPT set operator (MINUS on Oracle)"
	FeatureValuesStatement       Feature = "VALUES statement"
	FeatureQuantified            Feature = "ANY / ALL / SOME"
	FeatureAlterAddColumnKeyword Feature = "ADD COLUMN keyword"
	FeatureAlterMultipleActions  Feature = "multiple ALTER TABLE actions"

	FeatureRowValues           Feature = "row value comparisons"
	FeatureGroupByOrdinal      Feature = "GROUP BY column positions"
	FeatureAlterRenameCombined Feature = "ALTER TABLE combined RENAME COLUMN"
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
	FeatureNamedWindow,
	FeatureWindowFrameExclude,
	FeatureIgnoreNulls,
	FeatureWindowRangeInterval,
	FeatureArrayAgg,
	FeatureJSONAgg,
	FeatureBoolAgg,
	FeatureGrouping,
	FeatureCollate,
	FeatureAtTimeZone,
	FeatureExtract,
	FeatureIntervalLiteral,
	FeatureBitwise,
	FeatureBitwiseXor,
	FeatureUpsertTargetWhere,
	FeatureAlterColumnType,
	FeatureAlterColumnDefault,
	FeatureAlterColumnNotNull,
	FeatureAlterAddConstraint,
	FeatureAlterDropConstraint,
	FeatureAlterRenameTable,
	FeatureCreateViewOrReplace,
	FeatureCreateViewIfNotExists,
	FeatureDropViewIfExists,
	FeatureCreateSequence,
	FeatureDropSequence,
	FeatureDropSequenceIfExists,
	FeatureCreateTableAsSelect,
	FeatureCreateTemporaryTable,
	FeatureGeneratedColumn,
	FeatureIndexExpression,
	FeatureIndexDesc,
	FeatureIndexInclude,
	FeatureInsertIgnore,
	FeatureReplaceInto,
	FeatureAlterAddColumnIfNotExists,
	FeatureDropColumnIfExists,
	FeatureDropTableCascade,
	FeatureSequenceValues,
	FeatureIndexUsing,
	FeatureIndexConcurrently,
	FeatureViewCheckOption,
	FeatureCreateSchema,
	FeatureCreateSchemaIfNotExists,
	FeatureDropSchema,
	FeatureDropSchemaIfExists,
	FeatureDropSchemaCascade,
	FeatureCTESearch,
	FeatureCTECycle,
	FeatureCTECycleUsing,
	FeatureSelectInto,
	FeatureIdentity,
	FeatureCreateIfNotExists,
	FeatureBoolLiteral,
	FeatureUpsert,
	FeatureUpsertDoNothing,
	FeatureUpsertUpdateWhere,
	FeatureUpsertOnConstraint,
	FeatureMultiRowInsert,
	FeatureIsDistinctFrom,
	FeatureIsTrue,
	FeatureIsUnknown,
	FeatureRegexMatch,
	FeatureDropIfExists,
	FeatureTruncate,
	FeatureCreateIndexIfNotExists,
	FeaturePartialIndex,
	FeatureDropIndexIfExists,
	FeatureForeignKeyImplicitTarget,
	FeatureForeignKeyOnUpdate,
	FeatureForeignKeyDeleteExtended,
	FeatureDefaultValues,
	FeatureUpdateFrom,
	FeatureDeleteUsing,
	FeatureCTEMaterialized,
	FeatureDistinctOn,
	FeatureForUpdate,
	FeatureForShare,
	FeatureSkipLocked,
	FeatureNoWait,
	FeatureForNoKeyUpdate,
	FeatureForKeyShare,
	FeatureLockOf,
	FeatureLockWait,
	FeatureFetchWithTies,
	FeatureOffsetOnly,
	FeatureRollup,
	FeatureCube,
	FeatureGroupingSets,
	FeatureLateral,
	FeatureUpdateJoin,
	FeatureParenthesizedSetOps,
	FeatureSetOpAll,
	FeatureExcept,
	FeatureValuesStatement,
	FeatureQuantified,
	FeatureAlterAddColumnKeyword,
	FeatureAlterMultipleActions,
	FeatureRowValues,
	FeatureGroupByOrdinal,
	FeatureAlterRenameCombined,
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
// enforces completeness and that node behavior matches this matrix; the
// generated copy in docs/dialect-support.md is checked against it too.
var featureSupport = map[dialectID]map[Feature]SupportLevel{
	idPostgres: {
		FeatureAlterAddColumnIfNotExists: SupportNative,
		FeatureDropColumnIfExists:        SupportNative,
		FeatureDropTableCascade:          SupportNative,
		FeatureSequenceValues:            SupportNative,
		FeatureIndexUsing:                SupportNative,
		FeatureIndexConcurrently:         SupportNative,
		FeatureViewCheckOption:           SupportNative,
		FeatureCreateSchema:              SupportNative,
		FeatureCreateSchemaIfNotExists:   SupportNative,
		FeatureDropSchema:                SupportNative,
		FeatureDropSchemaIfExists:        SupportNative,
		FeatureDropSchemaCascade:         SupportNative,
		FeatureCTESearch:                 SupportNative,
		FeatureCTECycle:                  SupportNone,
		FeatureCTECycleUsing:             SupportNative,
		FeatureSelectInto:                SupportNative,
		FeatureAlterColumnType:           SupportNative,
		FeatureAlterColumnDefault:        SupportNative,
		FeatureAlterColumnNotNull:        SupportNative,
		FeatureAlterAddConstraint:        SupportNative,
		FeatureAlterDropConstraint:       SupportNative,
		FeatureAlterRenameTable:          SupportNative,
		FeatureCreateViewOrReplace:       SupportNative,
		FeatureCreateViewIfNotExists:     SupportNone,
		FeatureDropViewIfExists:          SupportNative,
		FeatureCreateSequence:            SupportNative,
		FeatureDropSequence:              SupportNative,
		FeatureDropSequenceIfExists:      SupportNative,
		FeatureCreateTableAsSelect:       SupportNative,
		FeatureCreateTemporaryTable:      SupportNative,
		FeatureGeneratedColumn:           SupportNative,
		FeatureIndexExpression:           SupportNative,
		FeatureIndexDesc:                 SupportNative,
		FeatureIndexInclude:              SupportNative,
		FeatureInsertIgnore:              SupportNone,
		FeatureReplaceInto:               SupportNone,
		FeatureILike:                     SupportNative,
		FeatureCollate:                   SupportNative,
		FeatureAtTimeZone:                SupportNative,
		FeatureExtract:                   SupportNative,
		FeatureIntervalLiteral:           SupportNative,
		FeatureBitwise:                   SupportNative,
		FeatureBitwiseXor:                SupportNative,
		FeatureUpsertTargetWhere:         SupportNative,
		FeatureReturning:                 SupportNative,
		FeatureNullsOrdering:             SupportNative,
		FeatureRightJoin:                 SupportNative,
		FeatureFullJoin:                  SupportNative,
		FeatureTableAliasAS:              SupportNative,
		FeatureRecursiveKW:               SupportNative,
		FeatureFilterClause:              SupportNative,
		FeatureAggOrderBy:                SupportNative,
		FeatureWithinGroup:               SupportNative,
		FeatureWindow:                    SupportNative,
		FeatureWindowFrameGroups:         SupportNative,
		FeatureIdentity:                  SupportNative,
		FeatureCreateIfNotExists:         SupportNative,
		FeatureBoolLiteral:               SupportNative,
		FeatureUpsert:                    SupportNative,
		FeatureUpsertDoNothing:           SupportNative,
		FeatureUpsertUpdateWhere:         SupportNative,
		FeatureUpsertOnConstraint:        SupportNative,
		FeatureNamedWindow:               SupportNative,
		FeatureWindowFrameExclude:        SupportNative,
		FeatureIgnoreNulls:               SupportNone,
		FeatureWindowRangeInterval:       SupportNative,
		FeatureArrayAgg:                  SupportNative,
		FeatureJSONAgg:                   SupportNative,
		FeatureBoolAgg:                   SupportNative,
		FeatureGrouping:                  SupportNative,
		FeatureMultiRowInsert:            SupportNative,
		FeatureIsDistinctFrom:            SupportNative,
		FeatureIsTrue:                    SupportNative,
		FeatureIsUnknown:                 SupportNative,
		FeatureRegexMatch:                SupportNative,
		FeatureDropIfExists:              SupportNative,
		FeatureTruncate:                  SupportNative,
		FeatureCreateIndexIfNotExists:    SupportNative,
		FeaturePartialIndex:              SupportNative,
		FeatureDropIndexIfExists:         SupportNative,
		FeatureForeignKeyImplicitTarget:  SupportNative,
		FeatureForeignKeyOnUpdate:        SupportNative,
		FeatureForeignKeyDeleteExtended:  SupportNative,
		FeatureDefaultValues:             SupportNative,
		FeatureUpdateFrom:                SupportNative,
		FeatureDeleteUsing:               SupportNative,
		FeatureCTEMaterialized:           SupportNative,
		FeatureDistinctOn:                SupportNative,
		FeatureForNoKeyUpdate:            SupportNative,
		FeatureForKeyShare:               SupportNative,
		FeatureLockOf:                    SupportNative,
		FeatureLockWait:                  SupportNone,
		FeatureFetchWithTies:             SupportNative,
		FeatureOffsetOnly:                SupportNative,
		FeatureForUpdate:                 SupportNative,
		FeatureForShare:                  SupportNative,
		FeatureSkipLocked:                SupportNative,
		FeatureNoWait:                    SupportNative,
		FeatureRollup:                    SupportNative,
		FeatureCube:                      SupportNative,
		FeatureGroupingSets:              SupportNative,
		FeatureLateral:                   SupportNative,
		FeatureUpdateJoin:                SupportNone,
		FeatureParenthesizedSetOps:       SupportNative,
		FeatureExcept:                    SupportNative,
		FeatureSetOpAll:                  SupportNative,
		FeatureValuesStatement:           SupportNative,
		FeatureQuantified:                SupportNative,
		FeatureAlterAddColumnKeyword:     SupportNative,
		FeatureAlterMultipleActions:      SupportNative,
		FeatureRowValues:                 SupportNative,
		FeatureGroupByOrdinal:            SupportNative,
		FeatureAlterRenameCombined:       SupportNone,
	},
	idMySQL: {
		FeatureAlterAddColumnIfNotExists: SupportNone,
		FeatureDropColumnIfExists:        SupportNone,
		FeatureDropTableCascade:          SupportNone,
		FeatureSequenceValues:            SupportNone,
		FeatureIndexUsing:                SupportNative,
		FeatureIndexConcurrently:         SupportNone,
		FeatureViewCheckOption:           SupportNative,
		FeatureCreateSchema:              SupportNative,
		FeatureCreateSchemaIfNotExists:   SupportNative,
		FeatureDropSchema:                SupportNative,
		FeatureDropSchemaIfExists:        SupportNative,
		FeatureDropSchemaCascade:         SupportNone,
		FeatureCTESearch:                 SupportNone,
		FeatureCTECycle:                  SupportNone,
		FeatureCTECycleUsing:             SupportNone,
		FeatureSelectInto:                SupportNone,
		FeatureAlterColumnType:           SupportNative,
		FeatureAlterColumnDefault:        SupportNative,
		FeatureAlterColumnNotNull:        SupportNone,
		FeatureAlterAddConstraint:        SupportNative,
		FeatureAlterDropConstraint:       SupportNative,
		FeatureAlterRenameTable:          SupportNative,
		FeatureCreateViewOrReplace:       SupportNative,
		FeatureCreateViewIfNotExists:     SupportNone,
		FeatureDropViewIfExists:          SupportNative,
		FeatureCreateSequence:            SupportNone,
		FeatureDropSequence:              SupportNone,
		FeatureDropSequenceIfExists:      SupportNone,
		FeatureCreateTableAsSelect:       SupportNative,
		FeatureCreateTemporaryTable:      SupportNative,
		FeatureGeneratedColumn:           SupportNative,
		FeatureIndexExpression:           SupportNative,
		FeatureIndexDesc:                 SupportNative,
		FeatureIndexInclude:              SupportNone,
		FeatureInsertIgnore:              SupportNative,
		FeatureReplaceInto:               SupportNative,
		FeatureILike:                     SupportEmulated,
		FeatureReturning:                 SupportNone,
		FeatureCollate:                   SupportNative,
		FeatureAtTimeZone:                SupportNone,
		FeatureExtract:                   SupportNative,
		FeatureIntervalLiteral:           SupportNone,
		FeatureBitwise:                   SupportNative,
		FeatureBitwiseXor:                SupportNative,
		FeatureUpsertTargetWhere:         SupportNone,
		FeatureNullsOrdering:             SupportEmulated,
		FeatureRightJoin:                 SupportNative,
		FeatureFullJoin:                  SupportNone,
		FeatureTableAliasAS:              SupportNative,
		FeatureRecursiveKW:               SupportNative,
		FeatureFilterClause:              SupportEmulated,
		FeatureAggOrderBy:                SupportNone,
		FeatureWithinGroup:               SupportNone,
		FeatureWindow:                    SupportNative,
		FeatureWindowFrameGroups:         SupportNone,
		FeatureIdentity:                  SupportNative,
		FeatureCreateIfNotExists:         SupportNative,
		FeatureBoolLiteral:               SupportNative,
		FeatureUpsert:                    SupportNative,
		FeatureUpsertDoNothing:           SupportNone,
		FeatureUpsertUpdateWhere:         SupportNone,
		FeatureUpsertOnConstraint:        SupportNone,
		FeatureMultiRowInsert:            SupportNative,
		FeatureIsDistinctFrom:            SupportEmulated,
		FeatureIsTrue:                    SupportNative,
		FeatureIsUnknown:                 SupportNative,
		FeatureRegexMatch:                SupportNative,
		FeatureDropIfExists:              SupportNative,
		FeatureTruncate:                  SupportNative,
		FeatureCreateIndexIfNotExists:    SupportNone,
		FeaturePartialIndex:              SupportNone,
		FeatureDropIndexIfExists:         SupportNone,
		FeatureForeignKeyImplicitTarget:  SupportNone,
		FeatureForeignKeyOnUpdate:        SupportNative,
		FeatureForeignKeyDeleteExtended:  SupportNative,
		FeatureDefaultValues:             SupportEmulated,
		FeatureUpdateFrom:                SupportNone,
		FeatureDeleteUsing:               SupportNone,
		FeatureCTEMaterialized:           SupportNone,
		FeatureDistinctOn:                SupportNone,
		FeatureForUpdate:                 SupportNative,
		FeatureForShare:                  SupportNative,
		FeatureSkipLocked:                SupportNative,
		FeatureNoWait:                    SupportNative,
		FeatureRollup:                    SupportNative,
		FeatureCube:                      SupportNone,
		FeatureGroupingSets:              SupportNone,
		FeatureLateral:                   SupportNative,
		FeatureUpdateJoin:                SupportNative,
		FeatureNamedWindow:               SupportNative,
		FeatureWindowFrameExclude:        SupportNone,
		FeatureIgnoreNulls:               SupportNone,
		FeatureWindowRangeInterval:       SupportNative,
		FeatureArrayAgg:                  SupportNone,
		FeatureJSONAgg:                   SupportNative,
		FeatureBoolAgg:                   SupportNone,
		FeatureGrouping:                  SupportNative,
		FeatureForNoKeyUpdate:            SupportNone,
		FeatureForKeyShare:               SupportNone,
		FeatureLockOf:                    SupportNative,
		FeatureLockWait:                  SupportNone,
		FeatureFetchWithTies:             SupportNone,
		FeatureOffsetOnly:                SupportEmulated,
		FeatureParenthesizedSetOps:       SupportNative,
		FeatureExcept:                    SupportNative,
		FeatureSetOpAll:                  SupportNative,
		FeatureValuesStatement:           SupportEmulated,
		FeatureQuantified:                SupportNative,
		FeatureAlterAddColumnKeyword:     SupportNative,
		FeatureAlterMultipleActions:      SupportNative,
		FeatureRowValues:                 SupportNative,
		FeatureGroupByOrdinal:            SupportNative,
		FeatureAlterRenameCombined:       SupportNative,
	},
	idSQLite: {
		FeatureAlterAddColumnIfNotExists: SupportNone,
		FeatureDropColumnIfExists:        SupportNone,
		FeatureDropTableCascade:          SupportNone,
		FeatureSequenceValues:            SupportNone,
		FeatureIndexUsing:                SupportNone,
		FeatureIndexConcurrently:         SupportNone,
		FeatureViewCheckOption:           SupportNone,
		FeatureCreateSchema:              SupportNone,
		FeatureCreateSchemaIfNotExists:   SupportNone,
		FeatureDropSchema:                SupportNone,
		FeatureDropSchemaIfExists:        SupportNone,
		FeatureDropSchemaCascade:         SupportNone,
		FeatureCTESearch:                 SupportNone,
		FeatureCTECycle:                  SupportNone,
		FeatureCTECycleUsing:             SupportNone,
		FeatureSelectInto:                SupportNone,
		FeatureAlterColumnType:           SupportNone,
		FeatureAlterColumnDefault:        SupportNone,
		FeatureAlterColumnNotNull:        SupportNone,
		FeatureAlterAddConstraint:        SupportNone,
		FeatureAlterDropConstraint:       SupportNone,
		FeatureAlterRenameTable:          SupportNative,
		FeatureCreateViewOrReplace:       SupportNone,
		FeatureCreateViewIfNotExists:     SupportNative,
		FeatureDropViewIfExists:          SupportNative,
		FeatureCreateSequence:            SupportNone,
		FeatureDropSequence:              SupportNone,
		FeatureDropSequenceIfExists:      SupportNone,
		FeatureCreateTableAsSelect:       SupportNative,
		FeatureCreateTemporaryTable:      SupportNative,
		FeatureGeneratedColumn:           SupportNative,
		FeatureIndexExpression:           SupportNative,
		FeatureIndexDesc:                 SupportNative,
		FeatureIndexInclude:              SupportNone,
		FeatureInsertIgnore:              SupportNative,
		FeatureReplaceInto:               SupportNative,
		FeatureILike:                     SupportEmulated,
		FeatureCollate:                   SupportNative,
		FeatureAtTimeZone:                SupportNone,
		FeatureExtract:                   SupportNone,
		FeatureIntervalLiteral:           SupportNone,
		FeatureBitwise:                   SupportNative,
		FeatureBitwiseXor:                SupportNone,
		FeatureUpsertTargetWhere:         SupportNative,
		FeatureReturning:                 SupportNative,
		FeatureNullsOrdering:             SupportNative,
		FeatureRightJoin:                 SupportNative,
		FeatureFullJoin:                  SupportNative,
		FeatureTableAliasAS:              SupportNative,
		FeatureRecursiveKW:               SupportNative,
		FeatureFilterClause:              SupportNative,
		FeatureAggOrderBy:                SupportNative,
		FeatureWithinGroup:               SupportNone,
		FeatureWindow:                    SupportNative,
		FeatureWindowFrameGroups:         SupportNative,
		FeatureIdentity:                  SupportEmulated,
		FeatureCreateIfNotExists:         SupportNative,
		FeatureBoolLiteral:               SupportNative,
		FeatureUpsert:                    SupportNative,
		FeatureUpsertDoNothing:           SupportNative,
		FeatureUpsertUpdateWhere:         SupportNative,
		FeatureUpsertOnConstraint:        SupportNone,
		FeatureMultiRowInsert:            SupportNative,
		FeatureIsDistinctFrom:            SupportNative,
		FeatureIsTrue:                    SupportNative,
		FeatureIsUnknown:                 SupportEmulated,
		FeatureRegexMatch:                SupportNone,
		FeatureNamedWindow:               SupportNative,
		FeatureWindowFrameExclude:        SupportNative,
		FeatureIgnoreNulls:               SupportNone,
		FeatureWindowRangeInterval:       SupportNone,
		FeatureArrayAgg:                  SupportNone,
		FeatureJSONAgg:                   SupportNative,
		FeatureBoolAgg:                   SupportNone,
		FeatureGrouping:                  SupportNone,
		FeatureDropIfExists:              SupportNative,
		FeatureTruncate:                  SupportNone,
		FeatureCreateIndexIfNotExists:    SupportNative,
		FeaturePartialIndex:              SupportNative,
		FeatureDropIndexIfExists:         SupportNative,
		FeatureForeignKeyImplicitTarget:  SupportNative,
		FeatureForeignKeyOnUpdate:        SupportNative,
		FeatureForeignKeyDeleteExtended:  SupportNative,
		FeatureDefaultValues:             SupportNative,
		FeatureUpdateFrom:                SupportNative,
		FeatureDeleteUsing:               SupportNone,
		FeatureCTEMaterialized:           SupportNative,
		FeatureDistinctOn:                SupportNone,
		FeatureForUpdate:                 SupportNone,
		FeatureForShare:                  SupportNone,
		FeatureSkipLocked:                SupportNone,
		FeatureNoWait:                    SupportNone,
		FeatureForNoKeyUpdate:            SupportNone,
		FeatureForKeyShare:               SupportNone,
		FeatureLockOf:                    SupportNone,
		FeatureLockWait:                  SupportNone,
		FeatureFetchWithTies:             SupportNone,
		FeatureOffsetOnly:                SupportEmulated,
		FeatureRollup:                    SupportNone,
		FeatureCube:                      SupportNone,
		FeatureGroupingSets:              SupportNone,
		FeatureLateral:                   SupportNone,
		FeatureUpdateJoin:                SupportNone,
		FeatureParenthesizedSetOps:       SupportNone,
		FeatureExcept:                    SupportNative,
		FeatureSetOpAll:                  SupportNone,
		FeatureValuesStatement:           SupportNative,
		FeatureQuantified:                SupportNone,
		FeatureAlterAddColumnKeyword:     SupportNative,
		FeatureAlterMultipleActions:      SupportNone,
		FeatureRowValues:                 SupportNative,
		FeatureGroupByOrdinal:            SupportNative,
		FeatureAlterRenameCombined:       SupportNone,
	},
	idOracle12: {
		FeatureAlterAddColumnIfNotExists: SupportNone,
		FeatureDropColumnIfExists:        SupportNone,
		FeatureDropTableCascade:          SupportNative,
		FeatureSequenceValues:            SupportNative,
		FeatureIndexUsing:                SupportNone,
		FeatureIndexConcurrently:         SupportNone,
		FeatureViewCheckOption:           SupportNative,
		FeatureCreateSchema:              SupportNone,
		FeatureCreateSchemaIfNotExists:   SupportNone,
		FeatureDropSchema:                SupportNone,
		FeatureDropSchemaIfExists:        SupportNone,
		FeatureDropSchemaCascade:         SupportNone,
		FeatureCTESearch:                 SupportNative,
		FeatureCTECycle:                  SupportNative,
		FeatureCTECycleUsing:             SupportNone,
		FeatureSelectInto:                SupportNone,
		FeatureAlterColumnType:           SupportNative,
		FeatureAlterColumnDefault:        SupportNative,
		FeatureAlterColumnNotNull:        SupportNative,
		FeatureAlterAddConstraint:        SupportNative,
		FeatureAlterDropConstraint:       SupportNative,
		FeatureAlterRenameTable:          SupportNative,
		FeatureCreateViewOrReplace:       SupportNative,
		FeatureCreateViewIfNotExists:     SupportNone,
		FeatureDropViewIfExists:          SupportNone,
		FeatureCreateSequence:            SupportNative,
		FeatureDropSequence:              SupportNative,
		FeatureDropSequenceIfExists:      SupportNone,
		FeatureCreateTableAsSelect:       SupportNative,
		FeatureCreateTemporaryTable:      SupportNative,
		FeatureGeneratedColumn:           SupportNative,
		FeatureIndexExpression:           SupportNative,
		FeatureIndexDesc:                 SupportNative,
		FeatureIndexInclude:              SupportNone,
		FeatureInsertIgnore:              SupportNone,
		FeatureReplaceInto:               SupportNone,
		FeatureILike:                     SupportEmulated,
		FeatureReturning:                 SupportNone,
		FeatureNullsOrdering:             SupportNative,
		FeatureRightJoin:                 SupportNative,
		FeatureFullJoin:                  SupportNative,
		FeatureTableAliasAS:              SupportEmulated,
		FeatureRecursiveKW:               SupportEmulated,
		FeatureFilterClause:              SupportEmulated,
		FeatureAggOrderBy:                SupportNone,
		FeatureWithinGroup:               SupportNative,
		FeatureWindow:                    SupportNative,
		FeatureWindowFrameGroups:         SupportNone,
		FeatureIdentity:                  SupportNative,
		FeatureCollate:                   SupportNone,
		FeatureAtTimeZone:                SupportNative,
		FeatureExtract:                   SupportNative,
		FeatureIntervalLiteral:           SupportNative,
		FeatureBitwise:                   SupportNone,
		FeatureBitwiseXor:                SupportNone,
		FeatureUpsertTargetWhere:         SupportNone,
		FeatureCreateIfNotExists:         SupportNone,
		FeatureBoolLiteral:               SupportEmulated,
		FeatureNamedWindow:               SupportNative,
		FeatureWindowFrameExclude:        SupportNone,
		FeatureIgnoreNulls:               SupportNative,
		FeatureWindowRangeInterval:       SupportNative,
		FeatureArrayAgg:                  SupportNone,
		FeatureJSONAgg:                   SupportNative,
		FeatureBoolAgg:                   SupportNone,
		FeatureGrouping:                  SupportNative,
		FeatureForNoKeyUpdate:            SupportNone,
		FeatureForKeyShare:               SupportNone,
		FeatureLockOf:                    SupportNative,
		FeatureLockWait:                  SupportNative,
		FeatureFetchWithTies:             SupportNative,
		FeatureOffsetOnly:                SupportNative,
		FeatureUpsert:                    SupportEmulated,
		FeatureUpsertDoNothing:           SupportNone,
		FeatureUpsertUpdateWhere:         SupportNative,
		FeatureUpsertOnConstraint:        SupportNone,
		FeatureMultiRowInsert:            SupportEmulated,
		FeatureIsDistinctFrom:            SupportEmulated,
		FeatureIsTrue:                    SupportEmulated,
		FeatureIsUnknown:                 SupportEmulated,
		FeatureRegexMatch:                SupportNative,
		FeatureDropIfExists:              SupportNone,
		FeatureTruncate:                  SupportNative,
		FeatureCreateIndexIfNotExists:    SupportNone,
		FeaturePartialIndex:              SupportNone,
		FeatureDropIndexIfExists:         SupportNone,
		FeatureForeignKeyImplicitTarget:  SupportNative,
		FeatureForeignKeyOnUpdate:        SupportNone,
		FeatureForeignKeyDeleteExtended:  SupportNone,
		FeatureDefaultValues:             SupportNone,
		FeatureUpdateFrom:                SupportNone,
		FeatureDeleteUsing:               SupportNone,
		FeatureCTEMaterialized:           SupportNone,
		FeatureDistinctOn:                SupportNone,
		FeatureForUpdate:                 SupportNative,
		FeatureForShare:                  SupportNone,
		FeatureSkipLocked:                SupportNative,
		FeatureNoWait:                    SupportNative,
		FeatureRollup:                    SupportNative,
		FeatureCube:                      SupportNative,
		FeatureGroupingSets:              SupportNative,
		FeatureLateral:                   SupportNone,
		FeatureUpdateJoin:                SupportNone,
		FeatureParenthesizedSetOps:       SupportNative,
		FeatureExcept:                    SupportEmulated,
		FeatureSetOpAll:                  SupportNone,
		FeatureValuesStatement:           SupportNone,
		FeatureQuantified:                SupportNative,
		FeatureAlterAddColumnKeyword:     SupportEmulated,
		FeatureAlterMultipleActions:      SupportNone,
		FeatureRowValues:                 SupportNone,
		FeatureGroupByOrdinal:            SupportNone,
		FeatureAlterRenameCombined:       SupportNone,
	},
	idOracle11: {
		FeatureAlterAddColumnIfNotExists: SupportNone,
		FeatureDropColumnIfExists:        SupportNone,
		FeatureDropTableCascade:          SupportNative,
		FeatureSequenceValues:            SupportNative,
		FeatureIndexUsing:                SupportNone,
		FeatureIndexConcurrently:         SupportNone,
		FeatureViewCheckOption:           SupportNative,
		FeatureCreateSchema:              SupportNone,
		FeatureCreateSchemaIfNotExists:   SupportNone,
		FeatureDropSchema:                SupportNone,
		FeatureDropSchemaIfExists:        SupportNone,
		FeatureDropSchemaCascade:         SupportNone,
		FeatureCTESearch:                 SupportNative,
		FeatureCTECycle:                  SupportNative,
		FeatureCTECycleUsing:             SupportNone,
		FeatureSelectInto:                SupportNone,
		FeatureAlterColumnType:           SupportNative,
		FeatureAlterColumnDefault:        SupportNative,
		FeatureAlterColumnNotNull:        SupportNative,
		FeatureAlterAddConstraint:        SupportNative,
		FeatureAlterDropConstraint:       SupportNative,
		FeatureAlterRenameTable:          SupportNative,
		FeatureCreateViewOrReplace:       SupportNative,
		FeatureCreateViewIfNotExists:     SupportNone,
		FeatureDropViewIfExists:          SupportNone,
		FeatureCreateSequence:            SupportNative,
		FeatureDropSequence:              SupportNative,
		FeatureDropSequenceIfExists:      SupportNone,
		FeatureCreateTableAsSelect:       SupportNative,
		FeatureCreateTemporaryTable:      SupportNative,
		FeatureGeneratedColumn:           SupportNative,
		FeatureIndexExpression:           SupportNative,
		FeatureIndexDesc:                 SupportNative,
		FeatureIndexInclude:              SupportNone,
		FeatureInsertIgnore:              SupportNone,
		FeatureReplaceInto:               SupportNone,
		FeatureILike:                     SupportEmulated,
		FeatureReturning:                 SupportNone,
		FeatureNullsOrdering:             SupportNative,
		FeatureRightJoin:                 SupportNative,
		FeatureFullJoin:                  SupportNative,
		FeatureTableAliasAS:              SupportEmulated,
		FeatureRecursiveKW:               SupportEmulated,
		FeatureFilterClause:              SupportEmulated,
		FeatureAggOrderBy:                SupportNone,
		FeatureWithinGroup:               SupportNative,
		FeatureWindow:                    SupportNative,
		FeatureWindowFrameGroups:         SupportNone,
		FeatureIdentity:                  SupportNone,
		FeatureCollate:                   SupportNone,
		FeatureAtTimeZone:                SupportNative,
		FeatureExtract:                   SupportNative,
		FeatureIntervalLiteral:           SupportNative,
		FeatureBitwise:                   SupportNone,
		FeatureBitwiseXor:                SupportNone,
		FeatureUpsertTargetWhere:         SupportNone,
		FeatureNamedWindow:               SupportNone,
		FeatureWindowFrameExclude:        SupportNone,
		FeatureIgnoreNulls:               SupportNative,
		FeatureWindowRangeInterval:       SupportNative,
		FeatureArrayAgg:                  SupportNone,
		FeatureJSONAgg:                   SupportNone,
		FeatureBoolAgg:                   SupportNone,
		FeatureGrouping:                  SupportNative,
		FeatureForNoKeyUpdate:            SupportNone,
		FeatureForKeyShare:               SupportNone,
		FeatureLockOf:                    SupportNative,
		FeatureLockWait:                  SupportNative,
		FeatureFetchWithTies:             SupportNone,
		FeatureOffsetOnly:                SupportEmulated,
		FeatureCreateIfNotExists:         SupportNone,
		FeatureBoolLiteral:               SupportEmulated,
		FeatureUpsert:                    SupportEmulated,
		FeatureUpsertDoNothing:           SupportNone,
		FeatureUpsertUpdateWhere:         SupportNative,
		FeatureUpsertOnConstraint:        SupportNone,
		FeatureMultiRowInsert:            SupportEmulated,
		FeatureIsDistinctFrom:            SupportEmulated,
		FeatureIsTrue:                    SupportEmulated,
		FeatureIsUnknown:                 SupportEmulated,
		FeatureRegexMatch:                SupportNative,
		FeatureDropIfExists:              SupportNone,
		FeatureTruncate:                  SupportNative,
		FeatureCreateIndexIfNotExists:    SupportNone,
		FeaturePartialIndex:              SupportNone,
		FeatureDropIndexIfExists:         SupportNone,
		FeatureForeignKeyImplicitTarget:  SupportNative,
		FeatureForeignKeyOnUpdate:        SupportNone,
		FeatureForeignKeyDeleteExtended:  SupportNone,
		FeatureDefaultValues:             SupportNone,
		FeatureUpdateFrom:                SupportNone,
		FeatureDeleteUsing:               SupportNone,
		FeatureCTEMaterialized:           SupportNone,
		FeatureDistinctOn:                SupportNone,
		FeatureForUpdate:                 SupportNative,
		FeatureForShare:                  SupportNone,
		FeatureSkipLocked:                SupportNative,
		FeatureNoWait:                    SupportNative,
		FeatureRollup:                    SupportNative,
		FeatureCube:                      SupportNative,
		FeatureGroupingSets:              SupportNative,
		FeatureLateral:                   SupportNone,
		FeatureUpdateJoin:                SupportNone,
		FeatureParenthesizedSetOps:       SupportNative,
		FeatureExcept:                    SupportEmulated,
		FeatureSetOpAll:                  SupportNone,
		FeatureValuesStatement:           SupportNone,
		FeatureQuantified:                SupportNative,
		FeatureAlterAddColumnKeyword:     SupportEmulated,
		FeatureAlterMultipleActions:      SupportNone,
		FeatureRowValues:                 SupportNone,
		FeatureGroupByOrdinal:            SupportNone,
		FeatureAlterRenameCombined:       SupportNone,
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
