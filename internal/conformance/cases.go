package conformance

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/denisaditya0/squill"
)

// Tables the cases build. Kept nil-free at the SQL level: NULL columns are
// written as Raw("NULL") because a nil Values argument is not a bound value.
var (
	words     = squill.T("squill_words")
	wordID    = squill.NewField[int64](words, "id")
	wordName  = squill.NewField[string](words, "name")
	wordGroup = squill.NewField[int64](words, "grp")

	upsert = squill.T("squill_upsert")
)

// Cases returns the semantic assertions, in the order the scripts run them.
func Cases() []Case {
	return []Case{
		{Name: "like_escape", Build: caseLikeEscape},
		{Name: "ilike_ascii", Build: caseILikeASCII},
		{Name: "nulls_last_asc", Build: caseNullsLastAsc},
		{Name: "nulls_last_desc", Build: caseNullsLastDesc},
		{Name: "offset_only", Build: caseOffsetOnly},
		{Name: "tuple_in", Build: caseTupleIn},
		{Name: "upsert_merge", Build: caseUpsertMerge},
		{Name: "optional_eq", Build: caseOptionalEq},
		{Name: "optional_ilike_prefix", Build: caseOptionalILikePrefix},
		{Name: "optional_null_semantics", Build: caseOptionalNull},
		{Name: "derived_join", Build: caseDerivedJoin},
		{Name: "least_nulls", Build: caseLeast},
		{Name: "date_trunc", Build: caseDateTrunc},
		{Name: "optional_eq_raw", Build: caseOptionalEqRaw},
		{Name: "param_raw", Build: caseParamRaw},
		{Name: "literal_values_raw", Build: caseLiteralValuesRaw},
	}
}

// seedWords recreates the shared fixture: a NULL group, a literal-percent name
// that an unescaped LIKE would also match, and a non-ASCII value to prove the
// script transport keeps bytes intact.
func seedWords(db *squill.DB) []squill.Statement {
	return []squill.Statement{
		db.RawSQL(`DROP TABLE IF EXISTS squill_words`),
		db.RawSQL(`CREATE TABLE squill_words (id INT PRIMARY KEY, name VARCHAR(64) NOT NULL, grp INT NULL)`),
		db.InsertInto(words).Columns("id", "name", "grp").
			Values(int64(1), "Alice", int64(2)).
			Values(int64(2), "ALICE", squill.Raw("NULL")).
			Values(int64(3), "Bob", int64(1)).
			Values(int64(4), "100%_x", int64(3)).
			Values(int64(5), "100ZZx", squill.Raw("NULL")).
			Values(int64(6), "İstanbul", squill.Raw("NULL")),
	}
}

// expectIDs renders a mismatch query: the result rows must be exactly ids, by
// membership and by count. Order is asserted separately, where it matters.
func expectIDs(db *squill.DB, q squill.Statement, ids ...int64) ([]string, error) {
	sql, err := embed(db.Dialect(), q)
	if err != nil {
		return nil, err
	}
	parts := []string{
		fmt.Sprintf("SELECT 1 WHERE (SELECT COUNT(*) FROM (%s) squill_got) <> %d", sql, len(ids)),
	}
	if len(ids) > 0 {
		parts = append(parts, fmt.Sprintf("SELECT 1 FROM (%s) squill_got WHERE squill_got.id NOT IN (%s)", sql, idList(ids)))
	}
	return parts, nil
}

// expectOrder renders a mismatch query that checks each row position, so an
// ordering emulation (NULLS LAST) cannot pass on membership alone.
func expectOrder(db *squill.DB, q squill.Statement, ids ...int64) ([]string, error) {
	sql, err := embed(db.Dialect(), q)
	if err != nil {
		return nil, err
	}
	parts := []string{
		fmt.Sprintf("SELECT 1 WHERE (SELECT COUNT(*) FROM (%s) squill_got) <> %d", sql, len(ids)),
	}
	for i, id := range ids {
		parts = append(parts, fmt.Sprintf(
			"SELECT 1 WHERE (SELECT squill_got.id FROM (%s) squill_got LIMIT 1 OFFSET %d) <> %d", sql, i, id))
	}
	return parts, nil
}

func idList(ids []int64) string {
	out := make([]string, len(ids))
	for i, id := range ids {
		out[i] = fmt.Sprint(id)
	}
	return strings.Join(out, ", ")
}

func mismatch(db *squill.DB, parts ...[]string) squill.Statement {
	var flat []string
	for _, p := range parts {
		flat = append(flat, p...)
	}
	return db.RawSQL(strings.Join(flat, "\nUNION ALL "))
}

// expectIDsRaw is expectIDs with the tested query rendered through ToRawSQL,
// so the generated script executes literal-mode SQL instead of the test-only
// inliner. Used by the *_raw conformance cases.
func expectIDsRaw(db *squill.DB, q squill.Statement, ids ...int64) ([]string, error) {
	sql, err := embedRaw(q)
	if err != nil {
		return nil, err
	}
	parts := []string{
		fmt.Sprintf("SELECT 1 WHERE (SELECT COUNT(*) FROM (%s) squill_got) <> %d", sql, len(ids)),
	}
	if len(ids) > 0 {
		parts = append(parts, fmt.Sprintf("SELECT 1 FROM (%s) squill_got WHERE squill_got.id NOT IN (%s)", sql, idList(ids)))
	}
	return parts, nil
}

// caseLikeEscape: LIKE ... ESCAPE must treat % and _ from data as literals.
// squill_words(5) "100ZZx" matches the unescaped pattern, so a broken ESCAPE
// rendering returns two rows instead of one.
func caseLikeEscape(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).Where(wordName.LikeEscape(squill.EscapeLike("100%_x")))
	parts, err := expectIDs(db, q, 4)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseILikeASCII: ILIKE is native on PostgreSQL and LOWER() LIKE LOWER()
// elsewhere; both must fold ASCII case and must not match a non-ASCII name.
func caseILikeASCII(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).Where(wordName.ILike("alice%"))
	parts, err := expectIDs(db, q, 1, 2)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseNullsLastAsc: NULLS LAST ascending, over the non-NULL rows. Grp values are
// 2, NULL, 1, 3, NULL, NULL, so the expected order is 3 (1), 1 (2), 4 (3).
func caseNullsLastAsc(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).Where(wordGroup.IsNotNull()).
		OrderBy(squill.Asc(wordGroup).NullsLast())
	parts, err := expectOrder(db, q, 3, 1, 4)
	if err != nil {
		return nil, nil, err
	}
	// The three NULL rows follow in whatever order the engine keeps them; only
	// membership is asserted for them.
	nulls := db.Select(wordID).From(words).Where(wordGroup.IsNull())
	nullParts, err := expectIDs(db, nulls, 2, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts, nullParts), nil
}

// caseNullsLastDesc: NULLS LAST descending over the non-NULL rows (emulated on
// MySQL/SQLite), so the descending order is 3 (id 4), 2 (id 1), 1 (id 3).
func caseNullsLastDesc(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).Where(wordGroup.IsNotNull()).
		OrderBy(squill.Desc(wordGroup).NullsLast())
	parts, err := expectOrder(db, q, 4, 1, 3)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseOffsetOnly: OFFSET without LIMIT (MySQL needs its 2^64-1 literal, SQLite
// -1). Two rows are skipped, so three remain.
func caseOffsetOnly(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).OrderBy(squill.Asc(wordID)).Offset(2)
	parts, err := expectIDs(db, q, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseTupleIn: row-value IN pairs the columns. (1,"Bob") must not match id 1
// ("Alice"), which an id-only render would do.
func caseTupleIn(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).
		Where(squill.Row(wordID, wordName).In(
			squill.RowVals(int64(1), "Bob"),
			squill.RowVals(int64(3), "Bob"),
		))
	parts, err := expectIDs(db, q, 3)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseUpsertMerge: the second insert conflicts on the primary key and updates
// only the name, so hits must keep the original value and one row must exist.
// PostgreSQL/SQLite render ON CONFLICT, MySQL ON DUPLICATE KEY UPDATE.
func caseUpsertMerge(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	setup := []squill.Statement{
		db.RawSQL(`DROP TABLE IF EXISTS squill_upsert`),
		db.RawSQL(`CREATE TABLE squill_upsert (id INT PRIMARY KEY, name VARCHAR(64) NOT NULL, hits INT NOT NULL)`),
		db.InsertInto(upsert).Columns("id", "name", "hits").
			Values(int64(1), "first", int64(1)),
		db.InsertInto(upsert).Columns("id", "name", "hits").
			Values(int64(1), "second", int64(2)).
			OnConflict("id").DoUpdate("name"),
	}
	check := db.RawSQL(fmt.Sprintf(`SELECT 1 WHERE (SELECT COUNT(*) FROM squill_upsert) <> 1
UNION ALL SELECT 1 WHERE (SELECT %[1]s FROM squill_upsert WHERE %[2]s = 1) <> 'second'
UNION ALL SELECT 1 WHERE (SELECT %[3]s FROM squill_upsert WHERE %[2]s = 1) <> 1`,
		db.Dialect().Quote("name"), db.Dialect().Quote("id"), db.Dialect().Quote("hits")))
	return setup, check, nil
}

// caseOptionalEq: the empty sentinel selects every non-NULL row, a real value
// selects only its equal, and the value stays literal (no wildcard expansion in
// equality).
func caseOptionalEq(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	all, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalEq(wordName, "")), 1, 2, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	bob, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalEq(wordName, "Bob")), 3)
	if err != nil {
		return nil, nil, err
	}
	literal, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalEq(wordName, "100%_x")), 4)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, all, bob, literal), nil
}

// caseOptionalILikePrefix: empty selects everything, a prefix is
// case-insensitive, and caller wildcards are literal (escaped) rather than
// expanding the pattern.
func caseOptionalILikePrefix(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	all, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalILikePrefix(wordName, "")), 1, 2, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	ali, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalILikePrefix(wordName, "ali")), 1, 2)
	if err != nil {
		return nil, nil, err
	}
	literal, err := expectIDs(db, db.Select(wordID).From(words).
		Where(squill.OptionalILikePrefix(wordName, "100%_")), 4)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, all, ali, literal), nil
}

// caseOptionalNull: the empty sentinel is true for every row, including a NULL
// column (the sentinel branch is a constant), while a real value excludes NULL
// because the comparison is unknown. Pinning both directions keeps the
// transport's "empty means all" promise honest.
func caseOptionalNull(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	tbl := squill.T("squill_optnull")
	id := squill.NewField[int64](tbl, "id")
	name := squill.NewField[string](tbl, "name")
	setup := []squill.Statement{
		db.RawSQL(`DROP TABLE IF EXISTS squill_optnull`),
		db.RawSQL(`CREATE TABLE squill_optnull (id INT PRIMARY KEY, name VARCHAR(64) NULL)`),
		db.InsertInto(tbl).Columns("id", "name").
			Values(int64(1), "Alice").
			Values(int64(2), squill.Raw("NULL")),
	}
	eqEmpty, err := expectIDs(db, db.Select(id).From(tbl).
		Where(squill.OptionalEq(name, "")), 1, 2)
	if err != nil {
		return nil, nil, err
	}
	eqValue, err := expectIDs(db, db.Select(id).From(tbl).
		Where(squill.OptionalEq(name, "Alice")), 1)
	if err != nil {
		return nil, nil, err
	}
	ilikeEmpty, err := expectIDs(db, db.Select(id).From(tbl).
		Where(squill.OptionalILikePrefix(name, "")), 1, 2)
	if err != nil {
		return nil, nil, err
	}
	return setup, mismatch(db, eqEmpty, eqValue, ilikeEmpty), nil
}

// caseDerivedJoin: two derived tables expose the same column names. Alias
// handles qualify every reference, so the join is unambiguous without any
// unqualified column (which the engine would reject here).
func caseDerivedJoin(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	a := squill.SubqueryAs(db.Select(wordID, wordName).From(words).Where(wordID.Lte(int64(2))), "a")
	b := squill.SubqueryAs(db.Select(wordID, wordName).From(words).Where(wordID.Gte(int64(2))), "b")
	q := db.Select(a.Field[int64]("id"), b.Field[string]("name")).From(a).
		InnerJoin(b, a.Field[int64]("id").EqField(b.Field[int64]("id")))
	parts, err := expectIDs(db, q, 2)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

func expectUnsupportedFunction(db *squill.DB, q squill.Statement, fn squill.Function) error {
	_, _, err := q.ToSQL()
	var ue *squill.UnsupportedFunctionError
	if !errors.As(err, &ue) || ue.Function != fn {
		return fmt.Errorf("expected UnsupportedFunctionError for %s on %s, got %v", fn, db.Dialect().Name(), err)
	}
	return nil
}

// caseLeast: Least ignores NULL arguments, so Least(NULL, 10) is 10 (ids 2, 5,
// 6 where grp is NULL) and Least(NULL, NULL) is NULL (all rows). Dialects whose
// cell is SupportNone must fail closed instead of silently propagating NULL.
func caseLeast(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	ten := db.Select(wordID).From(words).
		Where(squill.Least(wordGroup, squill.Val(int64(10))).Eq(int64(10)))
	nullTyped := squill.RawValue[int64]("CAST(NULL AS bigint)")
	allNull := db.Select(wordID).From(words).
		Where(squill.Least(nullTyped, nullTyped).IsNull())
	if squill.FunctionSupport(db.Dialect(), squill.FunctionLeast).Level == squill.SupportNone {
		for _, q := range []squill.Statement{ten, allNull} {
			if err := expectUnsupportedFunction(db, q, squill.FunctionLeast); err != nil {
				return nil, nil, err
			}
		}
		return nil, db.RawSQL(`SELECT 1 WHERE 1 = 0`), nil
	}
	tenParts, err := expectIDs(db, ten, 2, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	nullParts, err := expectIDs(db, allNull, 1, 2, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, tenParts, nullParts), nil
}

// caseDateTrunc: date_trunc truncates a timestamp to the start of each unit
// (ISO weeks start Monday). Every query filters the shared words fixture by an
// equality against the expected timestamp, so any wrong unit mapping yields
// rows; unsupported dialects must fail closed.
func caseDateTrunc(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	input := squill.RawValue[time.Time]("TIMESTAMP '2024-03-15 10:20:30'")
	checks := []struct {
		unit squill.DateUnit
		want string
	}{
		{squill.DateYear, "TIMESTAMP '2024-01-01 00:00:00'"},
		{squill.DateQuarter, "TIMESTAMP '2024-01-01 00:00:00'"},
		{squill.DateMonth, "TIMESTAMP '2024-03-01 00:00:00'"},
		{squill.DateWeek, "TIMESTAMP '2024-03-11 00:00:00'"},
		{squill.DateDay, "TIMESTAMP '2024-03-15 00:00:00'"},
		{squill.DateHour, "TIMESTAMP '2024-03-15 10:00:00'"},
		{squill.DateMinute, "TIMESTAMP '2024-03-15 10:20:00'"},
		{squill.DateSecond, "TIMESTAMP '2024-03-15 10:20:30'"},
	}
	var parts [][]string
	for _, c := range checks {
		q := db.Select(wordID).From(words).Where(
			squill.DateTrunc(c.unit, input).EqField(squill.RawValue[time.Time](c.want)))
		if squill.FunctionSupport(db.Dialect(), squill.FunctionDateTrunc).Level == squill.SupportNone {
			if err := expectUnsupportedFunction(db, q, squill.FunctionDateTrunc); err != nil {
				return nil, nil, err
			}
			continue
		}
		p, err := expectIDs(db, q, 1, 2, 3, 4, 5, 6)
		if err != nil {
			return nil, nil, err
		}
		parts = append(parts, p)
	}
	if len(parts) == 0 {
		return nil, db.RawSQL(`SELECT 1 WHERE 1 = 0`), nil
	}
	return seedWords(db), mismatch(db, parts...), nil
}

// caseOptionalEqRaw: OptionalEq emits the sentinel and the value at two
// positions; ToRawSQL inlines the literal at both occurrences (instead of
// reusing a placeholder) and keeps the same rows as the bound form.
func caseOptionalEqRaw(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	all, err := expectIDsRaw(db, db.Select(wordID).From(words).
		Where(squill.OptionalEq(wordName, "")), 1, 2, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	bob, err := expectIDsRaw(db, db.Select(wordID).From(words).
		Where(squill.OptionalEq(wordName, "Bob")), 3)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, all, bob), nil
}

// caseParamRaw: a Param shared by two predicates is inlined at each occurrence
// by ToRawSQL; the literal SQL returns the same rows as the reused placeholder.
func caseParamRaw(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	p := squill.Param(int64(2))
	q := db.Select(wordID).From(words).
		Where(squill.Or(wordID.LtExpr(p), wordID.GtExpr(p)))
	parts, err := expectIDsRaw(db, q, 1, 3, 4, 5, 6)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}

// caseLiteralValuesRaw exercises ToRawSQL for every supported value kind
// (bool, int, uint, float32/64, string with a quote, []byte, nil) on a real
// engine. Every comparison is true, so the only matching row is id 4.
func caseLiteralValuesRaw(db *squill.DB) ([]squill.Statement, squill.Statement, error) {
	q := db.Select(wordID).From(words).Where(
		wordID.Eq(int64(4)),
		squill.Raw("? = ?", true, true),
		squill.Raw("? = ?", uint64(7), uint64(7)),
		squill.Raw("? = ?", float32(1.5), float32(1.5)),
		squill.Raw("? = ?", 2.25, 2.25),
		squill.Raw("? = ?", "o'brien", "o'brien"),
		squill.Raw("? = ?", []byte{0x00, 0xde}, []byte{0x00, 0xde}),
		squill.Raw("? IS NULL", nil),
	)
	parts, err := expectIDsRaw(db, q, 4)
	if err != nil {
		return nil, nil, err
	}
	return seedWords(db), mismatch(db, parts), nil
}
