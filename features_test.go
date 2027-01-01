package squill_test

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
)

func TestSupportMatrix(t *testing.T) {
	builtins := squill.BuiltinDialects()
	matrix := squill.SupportMatrix()
	if len(matrix) != len(builtins) {
		t.Fatalf("SupportMatrix has %d rows, want %d", len(matrix), len(builtins))
	}
	for i, row := range matrix {
		d := builtins[i]
		if row.Dialect != d.Name() {
			t.Errorf("row %d dialect = %q, want %q", i, row.Dialect, d.Name())
		}
		for _, f := range squill.AllFeatures {
			lvl, ok := row.Features[f]
			if !ok {
				t.Errorf("matrix row %q missing feature %q", row.Dialect, f)
				continue
			}
			if lvl != d.Support(f) {
				t.Errorf("%s.Support(%q) = %v, matrix says %v", d.Name(), f, d.Support(f), lvl)
			}
			if supports := d.Supports(f); supports != (lvl == squill.SupportNative) {
				t.Errorf("%s.Supports(%q) = %v, but level is %v", d.Name(), f, supports, lvl)
			}
		}
	}
	md := squill.SupportMatrixMarkdown()
	for _, f := range squill.AllFeatures {
		if !strings.Contains(md, "| "+string(f)+" |") {
			t.Errorf("markdown matrix is missing feature %q", f)
		}
	}
}

// TestSupportLevelsMatchBehavior checks that the matrix in features.go agrees
// with what the nodes actually render: native -> syntax emitted as-is,
// emulated -> deterministic rewrite, unsupported -> *UnsupportedError.
func TestSupportLevelsMatchBehavior(t *testing.T) {
	contains := func(s string) func(string) bool {
		return func(sql string) bool { return strings.Contains(sql, s) }
	}

	nums := squill.T("nums")
	cases := []struct {
		feature  squill.Feature
		build    func(f *squill.DB) query
		native   func(sql string) bool
		emulated func(sql string) bool
	}{
		{
			feature: squill.FeatureILike,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(usersName.ILike("%x%"))
			},
			native: contains(" ILIKE "),
			emulated: func(sql string) bool {
				return strings.Contains(sql, "LOWER(") && strings.Contains(sql, ") LIKE LOWER(") && !strings.Contains(sql, " ILIKE ")
			},
		},
		{
			feature: squill.FeatureReturning,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("name").Values("x").Returning(usersID)
			},
			native:   contains(" RETURNING "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureNullsOrdering,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).OrderBy(squill.Desc(ordersTotal).NullsLast())
			},
			native: contains("NULLS LAST"),
			emulated: func(sql string) bool {
				return strings.Contains(sql, "IS NULL,") && !strings.Contains(sql, "NULLS LAST")
			},
		},
		{
			feature: squill.FeatureRightJoin,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).RightJoin(orders, ordersUserID.EqField(usersID))
			},
			native:   contains(" RIGHT JOIN "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureFullJoin,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).FullJoin(orders, ordersUserID.EqField(usersID))
			},
			native:   contains(" FULL OUTER JOIN "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureTableAliasAS,
			build: func(f *squill.DB) query {
				u := users.As("u")
				return f.Select(squill.NewField[string](u, "name")).From(u)
			},
			native: contains(" AS "),
			emulated: func(sql string) bool {
				return !strings.Contains(sql, " AS ") && strings.Contains(sql, "FROM ")
			},
		},
		{
			feature: squill.FeatureRecursiveKW,
			build: func(f *squill.DB) query {
				anchor := f.Select(squill.Raw("1 AS n"))
				step := f.Select(squill.Raw("n + 1")).From(nums).Where(squill.Raw("n < ?", int64(10)))
				cte := f.WithRecursive("nums", f.UnionAll(anchor, step)).Columns("n")
				return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
			},
			native: contains("WITH RECURSIVE "),
			emulated: func(sql string) bool {
				return strings.HasPrefix(sql, `WITH "`) && !strings.Contains(sql, "RECURSIVE")
			},
		},
		{
			feature: squill.FeatureFilterClause,
			build: func(f *squill.DB) query {
				return f.Select(squill.CountStar().Filter(usersActive.Eq(true))).From(users)
			},
			native: contains(" FILTER (WHERE "),
			emulated: func(sql string) bool {
				return strings.Contains(sql, "CASE WHEN") && strings.Contains(sql, "THEN 1 END") && !strings.Contains(sql, "FILTER (WHERE")
			},
		},
		{
			feature: squill.FeatureAggOrderBy,
			build: func(f *squill.DB) query {
				return f.Select(squill.Sum(ordersTotal).OrderBy(squill.Asc(ordersID))).From(orders)
			},
			native:   func(sql string) bool { return strings.Contains(sql, "SUM(") && strings.Contains(sql, " ORDER BY ") },
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureWithinGroup,
			build: func(f *squill.DB) query {
				return f.Select(squill.PercentileCont(0.5, ordersTotal)).From(orders)
			},
			native:   contains("WITHIN GROUP (ORDER BY "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureWindow,
			build: func(f *squill.DB) query {
				return f.Select(squill.RowNumber().Over(squill.OrderBy(squill.Asc(usersID)))).From(users)
			},
			native:   contains(" OVER (ORDER BY "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureWindowFrameGroups,
			build: func(f *squill.DB) query {
				return f.Select(squill.Sum(ordersTotal).Over(
					squill.OrderBy(ordersID),
					squill.GroupsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
				)).From(orders)
			},
			native:   contains("GROUPS BETWEEN UNBOUNDED PRECEDING AND CURRENT ROW"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureIdentity,
			build: func(f *squill.DB) query {
				return f.CreateTable("t").Column("id", squill.BigInt).PrimaryKey().Identity()
			},
			native: func(sql string) bool {
				return strings.Contains(sql, "IDENTITY") || strings.Contains(sql, "AUTO_INCREMENT")
			},
			emulated: contains("AUTOINCREMENT"),
		},
		{
			feature: squill.FeatureCreateIfNotExists,
			build: func(f *squill.DB) query {
				return f.CreateTable("t").IfNotExists().Column("id", squill.BigInt)
			},
			native:   contains("IF NOT EXISTS"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureBoolLiteral,
			build: func(f *squill.DB) query {
				return f.CreateTable("t").Column("active", squill.Bool).Default(true)
			},
			native:   contains("DEFAULT TRUE"),
			emulated: contains("DEFAULT 1"),
		},
		{
			feature: squill.FeatureUpsert,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email", "name").Values("a@x", "A").
					OnConflict("email").DoUpdate("name")
			},
			native: func(sql string) bool {
				return strings.Contains(sql, "ON CONFLICT") || strings.Contains(sql, "ON DUPLICATE KEY UPDATE")
			},
			emulated: contains("MERGE INTO"),
		},
		{
			feature: squill.FeatureUpsertDoNothing,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email").Values("a@x").
					OnConflict("email").DoNothing()
			},
			native:   contains("DO NOTHING"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureUpsertUpdateWhere,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email", "name").Values("a@x", "A").
					OnConflict("email").DoUpdate("name").
					Where(squill.Existing[bool]("active").Eq(true))
			},
			native: func(sql string) bool {
				return strings.Contains(sql, " WHERE ") &&
					(strings.Contains(sql, "DO UPDATE SET") || strings.Contains(sql, "WHEN MATCHED THEN UPDATE"))
			},
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureUpsertOnConstraint,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email", "name").Values("a@x", "A").
					OnConflict().OnConstraint("users_email_key").DoUpdate("name")
			},
			native:   contains("ON CONFLICT ON CONSTRAINT"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureMultiRowInsert,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("name").Values("a").Values("b")
			},
			native:   contains("), ("),
			emulated: contains("INSERT ALL"),
		},
		{
			feature: squill.FeatureIsDistinctFrom,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(usersName.IsDistinctFrom("x"))
			},
			native: contains("IS DISTINCT FROM"),
			emulated: func(sql string) bool {
				return (strings.Contains(sql, "IS NULL") || strings.Contains(sql, "<=>")) &&
					!strings.Contains(sql, "IS DISTINCT FROM")
			},
		},
		{
			feature: squill.FeatureIsTrue,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(squill.IsTrue(usersActive))
			},
			native:   contains(" IS TRUE"),
			emulated: contains(" = 1"),
		},
		{
			feature: squill.FeatureIsUnknown,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(squill.IsUnknown(usersActive))
			},
			native: contains(" IS UNKNOWN"),
			emulated: func(sql string) bool {
				return strings.Contains(sql, " IS NULL") && !strings.Contains(sql, "IS UNKNOWN")
			},
		},
		{
			feature: squill.FeatureRegexMatch,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(squill.RegexMatch(usersName, "^a"))
			},
			native: func(sql string) bool {
				return strings.Contains(sql, "REGEXP_LIKE(") || strings.Contains(sql, " ~ ")
			},
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureDropIfExists,
			build: func(f *squill.DB) query {
				return f.DropTable("t").IfExists()
			},
			native:   contains("IF EXISTS"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureTruncate,
			build: func(f *squill.DB) query {
				return f.Truncate("t")
			},
			native:   contains("TRUNCATE TABLE"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureCreateIndexIfNotExists,
			build: func(f *squill.DB) query {
				return f.CreateIndex("idx").On("users").Columns("email").IfNotExists()
			},
			native:   contains("CREATE INDEX IF NOT EXISTS"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeaturePartialIndex,
			build: func(f *squill.DB) query {
				return f.CreateIndex("idx").On("users").Columns("email").Where(squill.Raw("active = TRUE"))
			},
			native:   contains(" WHERE active = TRUE"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureDropIndexIfExists,
			build: func(f *squill.DB) query {
				return f.DropIndex("idx").IfExists()
			},
			native:   contains("DROP INDEX IF EXISTS"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForeignKeyImplicitTarget,
			build: func(f *squill.DB) query {
				return f.CreateTable("orders").Column("user_id", squill.BigInt).
					Table().ForeignKey([]string{"user_id"}, users)
			},
			native:   contains(`REFERENCES "users")`),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForeignKeyOnUpdate,
			build: func(f *squill.DB) query {
				return f.CreateTable("orders").Column("user_id", squill.BigInt).
					Table().ForeignKey([]string{"user_id"}, users, "id").OnUpdate("CASCADE")
			},
			native:   contains("ON UPDATE CASCADE"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForeignKeyDeleteExtended,
			build: func(f *squill.DB) query {
				return f.CreateTable("orders").Column("user_id", squill.BigInt).
					Table().ForeignKey([]string{"user_id"}, users, "id").OnDelete("NO ACTION")
			},
			native:   contains("ON DELETE NO ACTION"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureDefaultValues,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).DefaultValues()
			},
			native:   contains("DEFAULT VALUES"),
			emulated: contains("() VALUES ()"),
		},
		{
			feature: squill.FeatureUpdateFrom,
			build: func(f *squill.DB) query {
				return f.Update(users).Set("name", "x").From(orders).Where(ordersUserID.EqField(usersID))
			},
			native:   contains(" FROM "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureDeleteUsing,
			build: func(f *squill.DB) query {
				return f.DeleteFrom(users).Using(orders).Where(ordersUserID.EqField(usersID))
			},
			native:   contains(" USING "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureCTEMaterialized,
			build: func(f *squill.DB) query {
				cte := f.With("x", f.Select(squill.Raw("1 AS n"))).Materialized()
				return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
			},
			native:   contains("AS MATERIALIZED ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureDistinctOn,
			build: func(f *squill.DB) query {
				return f.Select(usersID).DistinctOn(usersName).From(users)
			},
			native:   contains("DISTINCT ON ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForUpdate,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForUpdate()
			},
			native:   contains("FOR UPDATE"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForShare,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForShare()
			},
			native:   contains("FOR SHARE"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureForNoKeyUpdate,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForNoKeyUpdate()
			},
			native: contains("FOR NO KEY UPDATE"),
		},
		{
			feature: squill.FeatureForKeyShare,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForKeyShare()
			},
			native: contains("FOR KEY SHARE"),
		},
		{
			feature: squill.FeatureLockOf,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForUpdateOf(usersID)
			},
			native: contains("FOR UPDATE OF "),
		},
		{
			feature: squill.FeatureLockWait,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).ForUpdate().Wait(5)
			},
			native: contains("FOR UPDATE WAIT 5"),
		},
		{
			feature: squill.FeatureFetchWithTies,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).OrderBy(squill.Asc(usersID)).Limit(2).WithTies()
			},
			native: contains("FETCH FIRST 2 ROWS WITH TIES"),
		},
		{
			feature: squill.FeatureOffsetOnly,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Offset(5)
			},
			// Native: a bare OFFSET with no LIMIT sentinel or wrapper.
			native: func(sql string) bool {
				return strings.Contains(sql, " OFFSET 5") &&
					!strings.Contains(sql, "LIMIT") && !strings.Contains(sql, "ROWNUM")
			},
			// Emulated: MySQL pins LIMIT to the max uint64, SQLite to -1,
			// Oracle 11g wraps the statement in a ROWNUM subquery.
			emulated: func(sql string) bool {
				return strings.Contains(sql, "LIMIT 18446744073709551615 OFFSET 5") ||
					strings.Contains(sql, "LIMIT -1 OFFSET 5") ||
					strings.Contains(sql, "ROWNUM")
			},
		},
		{
			feature: squill.FeatureNamedWindow,
			build: func(f *squill.DB) query {
				w := squill.Window("w", squill.PartitionBy(usersActive))
				return f.Select(squill.RowNumber().OverNamed("w")).From(users).Window(w)
			},
			native: contains("WINDOW "),
		},
		{
			feature: squill.FeatureWindowFrameExclude,
			build: func(f *squill.DB) query {
				return f.Select(squill.Sum(ordersTotal).Over(
					squill.OrderBy(ordersID),
					squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
					squill.ExcludeCurrentRow(),
				)).From(orders)
			},
			native: contains("EXCLUDE CURRENT ROW"),
		},
		{
			feature: squill.FeatureIgnoreNulls,
			build: func(f *squill.DB) query {
				return f.Select(squill.FirstValue(usersName).
					IgnoreNulls().
					Over(squill.OrderBy(usersID))).From(users)
			},
			native: contains("IGNORE NULLS"),
		},
		{
			feature: squill.FeatureWindowRangeInterval,
			build: func(f *squill.DB) query {
				return f.Select(squill.Sum(ordersTotal).Over(
					squill.OrderBy(ordersID),
					squill.RangeBetween(squill.PrecedingInterval(1, squill.IntervalDay), squill.CurrentRow()),
				)).From(orders)
			},
			native: contains("INTERVAL"),
		},
		{
			feature: squill.FeatureArrayAgg,
			build: func(f *squill.DB) query {
				return f.Select(squill.ArrayAgg(usersID)).From(users)
			},
			native: contains("ARRAY_AGG("),
		},
		{
			feature: squill.FeatureJSONAgg,
			build: func(f *squill.DB) query {
				return f.Select(squill.JSONAgg(usersID)).From(users)
			},
			native: func(sql string) bool {
				return strings.Contains(strings.ToUpper(sql), "JSON_") && strings.Contains(sql, "(")
			},
		},
		{
			feature: squill.FeatureBoolAgg,
			build: func(f *squill.DB) query {
				return f.Select(squill.BoolAnd(usersActive)).From(users)
			},
			native: contains("BOOL_AND("),
		},
		{
			feature: squill.FeatureGrouping,
			build: func(f *squill.DB) query {
				return f.Select(usersActive, squill.Grouping(usersActive)).
					From(users).GroupBy(usersActive).Rollup(usersActive)
			},
			native: contains("GROUPING("),
		},
		{
			feature: squill.FeatureCollate,
			build: func(f *squill.DB) query {
				return f.Select(squill.Collate(usersName, "C")).From(users)
			},
			native: contains("COLLATE "),
		},
		{
			feature: squill.FeatureAtTimeZone,
			build: func(f *squill.DB) query {
				return f.Select(squill.AtTimeZone(usersID, "UTC")).From(users)
			},
			native: contains("AT TIME ZONE 'UTC'"),
		},
		{
			feature: squill.FeatureExtract,
			build: func(f *squill.DB) query {
				return f.Select(squill.Extract(squill.ExtractYear, usersID)).From(users)
			},
			native: contains("EXTRACT(YEAR FROM "),
		},
		{
			feature: squill.FeatureIntervalLiteral,
			build: func(f *squill.DB) query {
				return f.Select(squill.IntervalValue(1, squill.IntervalDay)).From(users)
			},
			native: contains("INTERVAL"),
		},
		{
			feature: squill.FeatureBitwise,
			build: func(f *squill.DB) query {
				return f.Select(squill.BitAnd(usersID, usersID)).From(users)
			},
			native: contains(" & "),
		},
		{
			feature: squill.FeatureBitwiseXor,
			build: func(f *squill.DB) query {
				return f.Select(squill.BitXor(usersID, usersID)).From(users)
			},
			native: func(sql string) bool {
				return strings.Contains(sql, " # ") || strings.Contains(sql, " ^ ")
			},
		},
		{
			feature: squill.FeatureUpsertTargetWhere,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email", "active").Values("a@x", true).
					OnConflict("email").
					TargetWhere(squill.Existing[bool]("active").Eq(true)).
					DoUpdate("active")
			},
			native: contains(") WHERE "),
		},
		{
			feature: squill.FeatureAlterColumnType,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").AlterColumn("name", squill.Text)
			},
			native: func(sql string) bool {
				return strings.Contains(sql, "ALTER COLUMN") || strings.Contains(sql, "MODIFY")
			},
		},
		{
			feature: squill.FeatureAlterColumnDefault,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").ColumnDefault("active", true)
			},
			native: contains("DEFAULT "),
		},
		{
			feature: squill.FeatureAlterColumnNotNull,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").SetNotNull("name")
			},
			native: contains("NOT NULL"),
		},
		{
			feature: squill.FeatureAlterAddConstraint,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").AddUnique("users_name_uq", "name")
			},
			native: contains("ADD CONSTRAINT"),
		},
		{
			feature: squill.FeatureAlterDropConstraint,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").DropConstraint("users_name_uq", squill.ConstraintUnique)
			},
			native: contains("DROP "),
		},
		{
			feature: squill.FeatureAlterRenameTable,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").RenameTable("people")
			},
			native: contains("RENAME TO"),
		},
		{
			feature: squill.FeatureCreateViewOrReplace,
			build: func(f *squill.DB) query {
				return f.CreateView("v", f.Select(usersID).From(users)).OrReplace()
			},
			native: contains("OR REPLACE VIEW"),
		},
		{
			feature: squill.FeatureCreateViewIfNotExists,
			build: func(f *squill.DB) query {
				return f.CreateView("v", f.Select(usersID).From(users)).IfNotExists()
			},
			native: contains("VIEW IF NOT EXISTS"),
		},
		{
			feature: squill.FeatureDropViewIfExists,
			build: func(f *squill.DB) query {
				return f.DropView("v").IfExists()
			},
			native: contains("DROP VIEW IF EXISTS"),
		},
		{
			feature: squill.FeatureCreateSequence,
			build: func(f *squill.DB) query {
				return f.CreateSequence("users_seq").Start(1).IncrementBy(1)
			},
			native: contains("CREATE SEQUENCE"),
		},
		{
			feature: squill.FeatureDropSequence,
			build: func(f *squill.DB) query {
				return f.DropSequence("users_seq")
			},
			native: contains("DROP SEQUENCE"),
		},
		{
			feature: squill.FeatureDropSequenceIfExists,
			build: func(f *squill.DB) query {
				return f.DropSequence("users_seq").IfExists()
			},
			native: contains("DROP SEQUENCE IF EXISTS"),
		},
		{
			feature: squill.FeatureCreateTableAsSelect,
			build: func(f *squill.DB) query {
				return f.CreateTableAs("active_users", f.Select(usersID).From(users).Where(usersActive.Eq(true)))
			},
			native: contains("CREATE TABLE"),
		},
		{
			feature: squill.FeatureCreateTemporaryTable,
			build: func(f *squill.DB) query {
				return f.CreateTable("tmp").Temporary().Column("id", squill.Int32)
			},
			native: contains("TEMPORARY TABLE"),
		},
		{
			feature: squill.FeatureGeneratedColumn,
			build: func(f *squill.DB) query {
				return f.CreateTable("gen").
					Column("a", squill.Int32).
					Column("b", squill.Int32).GeneratedAs(squill.Raw("a + 1"))
			},
			native: contains("GENERATED ALWAYS AS ("),
		},
		{
			feature: squill.FeatureIndexExpression,
			build: func(f *squill.DB) query {
				return f.CreateIndex("users_lower_name").On("users").Expressions(squill.Raw("lower(name)"))
			},
			native: contains("lower(name)"),
		},
		{
			feature: squill.FeatureIndexDesc,
			build: func(f *squill.DB) query {
				return f.CreateIndex("users_id_desc").On("users").Columns("id").Descend("id")
			},
			native: contains(" DESC"),
		},
		{
			feature: squill.FeatureIndexInclude,
			build: func(f *squill.DB) query {
				return f.CreateIndex("users_id_inc").On("users").Columns("id").Include("name")
			},
			native: contains(" INCLUDE ("),
		},
		{
			feature: squill.FeatureInsertIgnore,
			build: func(f *squill.DB) query {
				return f.InsertInto(users).Columns("email").Values("a@x").Ignore()
			},
			native: contains("IGNORE"),
		},
		{
			feature: squill.FeatureReplaceInto,
			build: func(f *squill.DB) query {
				return f.ReplaceInto(users).Columns("email").Values("a@x")
			},
			native: contains("REPLACE"),
		},
		{
			feature: squill.FeatureAlterAddColumnIfNotExists,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").AddColumn("age", squill.Int32, squill.WithIfNotExists())
			},
			native: contains("IF NOT EXISTS"),
		},
		{
			feature: squill.FeatureDropColumnIfExists,
			build: func(f *squill.DB) query {
				return f.AlterTable("users").DropColumnIfExists("age")
			},
			native: contains("IF EXISTS"),
		},
		{
			feature: squill.FeatureDropTableCascade,
			build: func(f *squill.DB) query {
				return f.DropTable("users").Cascade()
			},
			native: contains("CASCADE"),
		},
		{
			feature: squill.FeatureSequenceValues,
			build: func(f *squill.DB) query {
				return f.Select(squill.NextVal("users_seq"))
			},
			native: func(sql string) bool {
				u := strings.ToUpper(sql)
				return strings.Contains(u, "NEXTVAL")
			},
		},
		{
			feature: squill.FeatureIndexUsing,
			build: func(f *squill.DB) query {
				return f.CreateIndex("users_id_idx").On("users").Columns("id").Using("btree")
			},
			native: contains("USING btree"),
		},
		{
			feature: squill.FeatureIndexConcurrently,
			build: func(f *squill.DB) query {
				return f.CreateIndex("users_id_idx").On("users").Columns("id").Concurrently()
			},
			native: contains("CONCURRENTLY"),
		},
		{
			feature: squill.FeatureViewCheckOption,
			build: func(f *squill.DB) query {
				return f.CreateView("v", f.Select(usersID).From(users)).WithCheckOption()
			},
			native: contains("WITH CHECK OPTION"),
		},
		{
			feature: squill.FeatureCreateSchema,
			build: func(f *squill.DB) query {
				return f.CreateSchema("app")
			},
			native: contains("CREATE SCHEMA"),
		},
		{
			feature: squill.FeatureCreateSchemaIfNotExists,
			build: func(f *squill.DB) query {
				return f.CreateSchema("app").IfNotExists()
			},
			native: contains("IF NOT EXISTS"),
		},
		{
			feature: squill.FeatureDropSchema,
			build: func(f *squill.DB) query {
				return f.DropSchema("app")
			},
			native: contains("DROP SCHEMA"),
		},
		{
			feature: squill.FeatureDropSchemaIfExists,
			build: func(f *squill.DB) query {
				return f.DropSchema("app").IfExists()
			},
			native: contains("IF EXISTS"),
		},
		{
			feature: squill.FeatureDropSchemaCascade,
			build: func(f *squill.DB) query {
				return f.DropSchema("app").Cascade()
			},
			native: contains("CASCADE"),
		},
		{
			feature: squill.FeatureCTESearch,
			build: func(f *squill.DB) query {
				q := f.UnionAll(
					f.Select(squill.Raw("1 AS n")),
					f.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
				)
				cte := f.WithRecursive("nums", q).SearchDepthFirst([]string{"n"}, "ord")
				return f.Select(squill.Raw("n"), squill.Raw("ord")).From(cte.Ref()).With(cte)
			},
			native: contains("SEARCH DEPTH FIRST BY "),
		},
		{
			feature: squill.FeatureCTECycle,
			build: func(f *squill.DB) query {
				q := f.UnionAll(
					f.Select(squill.Raw("1 AS n")),
					f.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
				)
				cte := f.WithRecursive("nums", q).Cycle([]string{"n"}, "is_cycle", true, false)
				return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
			},
			native: contains(" CYCLE "),
		},
		{
			feature: squill.FeatureCTECycleUsing,
			build: func(f *squill.DB) query {
				q := f.UnionAll(
					f.Select(squill.Raw("1 AS n")),
					f.Select(squill.Raw("n + 1")).From(squill.T("nums")).Where(squill.Raw("n < 3")),
				)
				cte := f.WithRecursive("nums", q).
					Cycle([]string{"n"}, "is_cycle", true, false).
					CycleUsing("path")
				return f.Select(squill.Raw("n")).From(cte.Ref()).With(cte)
			},
			native: contains(" USING "),
		},
		{
			feature: squill.FeatureSelectInto,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Into("users_copy")
			},
			native: contains(" INTO "),
		},
		{
			feature: squill.FeatureRollup,
			build: func(f *squill.DB) query {
				return f.Select(usersActive, squill.CountStar()).From(users).GroupBy(usersActive).Rollup(usersID)
			},
			native:   contains("ROLLUP ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureCube,
			build: func(f *squill.DB) query {
				return f.Select(usersActive).From(users).GroupBy(usersActive).Cube(usersID)
			},
			native:   contains("CUBE ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureGroupingSets,
			build: func(f *squill.DB) query {
				return f.Select(usersActive).From(users).GroupBy(usersActive).GroupingSets([]any{usersActive, usersID}, []any{usersActive}, []any{})
			},
			native:   contains("GROUPING SETS ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureLateral,
			build: func(f *squill.DB) query {
				sub := f.Select(ordersTotal).From(orders).Where(ordersUserID.EqField(usersID))
				return f.Select(usersID).From(users).CrossJoin(squill.Lateral(sub, "x"))
			},
			native:   contains("LATERAL ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureUpdateJoin,
			build: func(f *squill.DB) query {
				return f.Update(users).Join(orders, ordersUserID.EqField(usersID)).Set("name", "x").Where(usersID.Eq(int64(1)))
			},
			native:   contains(" JOIN "),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureParenthesizedSetOps,
			build: func(f *squill.DB) query {
				return f.Union(f.Select(usersID).From(users), f.Select(usersID).From(users)).Parenthesized()
			},
			native:   contains("(SELECT"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureExcept,
			build: func(f *squill.DB) query {
				return f.Except(f.Select(usersID).From(users), f.Select(ordersUserID).From(orders))
			},
			native:   contains(" EXCEPT "),
			emulated: func(sql string) bool { return strings.Contains(sql, " MINUS ") && !strings.Contains(sql, "EXCEPT") },
		},
		{
			feature: squill.FeatureSetOpAll,
			build: func(f *squill.DB) query {
				return f.IntersectAll(f.Select(usersID).From(users), f.Select(ordersUserID).From(orders))
			},
			native:   contains("INTERSECT ALL"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureValuesStatement,
			build: func(f *squill.DB) query {
				return f.Values([]any{int64(1), "a"}, []any{int64(2), "b"})
			},
			native:   contains("VALUES ("),
			emulated: contains("VALUES ROW("),
		},
		{
			feature: squill.FeatureQuantified,
			build: func(f *squill.DB) query {
				sub := f.Select(ordersTotal).From(orders)
				return f.Select(usersID).From(users).Where(squill.Any(ordersTotal, ">", sub))
			},
			native:   contains(" ANY ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureAlterAddColumnKeyword,
			build: func(f *squill.DB) query {
				return f.AlterTable("t").AddColumn("c", squill.Int32)
			},
			native:   contains("ADD COLUMN"),
			emulated: contains("ADD ("),
		},
		{
			feature: squill.FeatureAlterMultipleActions,
			build: func(f *squill.DB) query {
				return f.AlterTable("t").AddColumn("c", squill.Int32).DropColumn("d")
			},
			native:   contains(", DROP COLUMN"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureRowValues,
			build: func(f *squill.DB) query {
				return f.Select(usersID).From(users).Where(squill.Row(usersID, usersName).Eq(squill.RowVals(int64(1), "a")))
			},
			native:   contains(") = ("),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureGroupByOrdinal,
			build: func(f *squill.DB) query {
				return f.Select(usersName, squill.CountStar()).From(users).GroupBy(squill.Ordinal(1))
			},
			native:   contains("GROUP BY 1"),
			emulated: func(string) bool { return true },
		},
		{
			feature: squill.FeatureAlterRenameCombined,
			build: func(f *squill.DB) query {
				return f.AlterTable("t").AddColumn("c", squill.Int32).RenameColumn("a", "b")
			},
			native:   contains("RENAME COLUMN"),
			emulated: func(string) bool { return true },
		},
	}

	for _, tc := range cases {
		for _, d := range squill.BuiltinDialects() {
			t.Run(string(tc.feature)+"/"+d.Name(), func(t *testing.T) {
				sql, _, err := tc.build(squill.New(d)).ToSQL()
				switch lvl := d.Support(tc.feature); lvl {
				case squill.SupportNative:
					if err != nil {
						t.Fatalf("native feature returned error: %v", err)
					}
					if !tc.native(sql) {
						t.Errorf("native rendering not as expected:\n%s", sql)
					}
				case squill.SupportEmulated:
					if err != nil {
						t.Fatalf("emulated feature returned error: %v", err)
					}
					if tc.emulated != nil && !tc.emulated(sql) {
						t.Errorf("emulated rendering not as expected:\n%s", sql)
					}
				default: // SupportNone
					var ue *squill.UnsupportedError
					if !errors.As(err, &ue) || ue.Feature != tc.feature {
						t.Errorf("want UnsupportedError{%s}, got %v", tc.feature, err)
					}
				}
			})
		}
	}
}

// TestREADMESupportMatrixInSync keeps the generated matrix in
// docs/dialect-support.md in sync with featureSupport. Update with:
// SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync
func TestREADMESupportMatrixInSync(t *testing.T) {
	const start = "<!-- support-matrix:start -->"
	const end = "<!-- support-matrix:end -->"
	const path = "docs/dialect-support.md"

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	content := strings.ReplaceAll(string(raw), "\r\n", "\n")
	i := strings.Index(content, start)
	j := strings.Index(content, end)
	if i < 0 || j < 0 || j < i {
		t.Fatalf("%s is missing the %s / %s markers", path, start, end)
	}
	got := strings.TrimSpace(content[i+len(start) : j])
	want := strings.TrimSpace(squill.SupportMatrixMarkdown())
	if got == want {
		return
	}
	if os.Getenv("SQUILL_UPDATE_DOCS") == "1" {
		updated := content[:i+len(start)] + "\n" + want + "\n" + content[j:]
		if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("%s support matrix is out of date.\n"+
		"Update with: SQUILL_UPDATE_DOCS=1 go test -run TestREADMESupportMatrixInSync\n"+
		"--- got ---\n%s\n--- want ---\n%s", path, got, want)
}
