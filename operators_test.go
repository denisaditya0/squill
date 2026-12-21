package squill_test

import (
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

func TestClauseOrderIndependence(t *testing.T) {
	// Methods may be called in any order: each appends to its own clause slice,
	// and rendering always emits the canonical SQL order
	// SELECT -> FROM -> JOIN -> WHERE -> GROUP BY -> HAVING -> WINDOW ->
	// ORDER BY -> LIMIT/OFFSET/FETCH -> FOR UPDATE.
	build := func(d squill.Dialect, lock bool) query {
		q := squill.New(d).
			Select(usersActive, usersName, squill.CountStar()).
			Limit(5).Offset(2).
			OrderBy(squill.Desc(usersID), squill.Asc(usersName)).
			Having(squill.CountStar().Gt(int64(1))).
			GroupBy(usersActive, usersName).
			Where(usersActive.Eq(true)).
			From(users)
		if lock {
			return q.ForUpdate()
		}
		return q
	}

	check(t, "clause order pg", build(squill.Postgres, true),
		`SELECT "users"."active", "users"."name", COUNT(*) FROM "users" WHERE "users"."active" = $1 GROUP BY "users"."active", "users"."name" HAVING COUNT(*) > $2 ORDER BY "users"."id" DESC, "users"."name" ASC LIMIT 5 OFFSET 2 FOR UPDATE`,
		[]any{true, int64(1)})

	check(t, "clause order mysql", build(squill.MySQL, true),
		"SELECT `users`.`active`, `users`.`name`, COUNT(*) FROM `users` WHERE `users`.`active` = ? GROUP BY `users`.`active`, `users`.`name` HAVING COUNT(*) > ? ORDER BY `users`.`id` DESC, `users`.`name` ASC LIMIT 5 OFFSET 2 FOR UPDATE",
		[]any{true, int64(1)})

	check(t, "clause order sqlite", build(squill.SQLite, false),
		`SELECT "users"."active", "users"."name", COUNT(*) FROM "users" WHERE "users"."active" = ? GROUP BY "users"."active", "users"."name" HAVING COUNT(*) > ? ORDER BY "users"."id" DESC, "users"."name" ASC LIMIT 5 OFFSET 2`,
		[]any{true, int64(1)})

	check(t, "clause order oracle12", build(squill.Oracle12, true),
		`SELECT "users"."active", "users"."name", COUNT(*) FROM "users" WHERE "users"."active" = :1 GROUP BY "users"."active", "users"."name" HAVING COUNT(*) > :2 ORDER BY "users"."id" DESC, "users"."name" ASC OFFSET 2 ROWS FETCH NEXT 5 ROWS ONLY FOR UPDATE`,
		[]any{true, int64(1)})

	// Oracle 11g wraps the ROWNUM emulation around the finished body; the lock
	// clause follows the wrapper.
	check(t, "clause order oracle11", build(squill.Oracle11, true),
		`SELECT * FROM (SELECT sqlb_w.*, ROWNUM sqlb_rn FROM (SELECT "users"."active", "users"."name", COUNT(*) FROM "users" WHERE "users"."active" = :1 GROUP BY "users"."active", "users"."name" HAVING COUNT(*) > :2 ORDER BY "users"."id" DESC, "users"."name" ASC) sqlb_w WHERE ROWNUM <= 7) WHERE sqlb_rn > 2 FOR UPDATE`,
		[]any{true, int64(1)})
}

func TestCollate(t *testing.T) {
	check(t, "collate pg", pg.Default.Select(squill.Collate(usersName, "C")).From(users),
		`SELECT ("users"."name" COLLATE "C") FROM "users"`, nil)

	check(t, "collate mysql", mysql.Default.Select(squill.Collate(usersName, "utf8mb4_bin")).From(users),
		"SELECT (`users`.`name` COLLATE `utf8mb4_bin`) FROM `users`", nil)

	check(t, "collate sqlite", sqlite.Default.Select(squill.Collate(usersName, "NOCASE")).From(users),
		`SELECT ("users"."name" COLLATE "NOCASE") FROM "users"`, nil)

	checkErr(t, "collate oracle12", oracle.Default.Select(squill.Collate(usersName, "BINARY_CI")).From(users), squill.FeatureCollate)
	checkErr(t, "collate oracle11", oracle.V11.Select(squill.Collate(usersName, "BINARY_CI")).From(users), squill.FeatureCollate)

	// The collation name is identifier-quoted: an embedded quote is doubled.
	check(t, "collate quote escaping", pg.Default.Select(squill.Collate(usersName, `a"b`)).From(users),
		`SELECT ("users"."name" COLLATE "a""b") FROM "users"`, nil)
	expectErrContains(t, "collate empty", pg.Default.Select(squill.Collate(usersName, "")).From(users),
		"requires a collation name")
}

func TestAtTimeZone(t *testing.T) {
	check(t, "at time zone pg", pg.Default.Select(squill.AtTimeZone(usersID, "UTC")).From(users),
		`SELECT ("users"."id" AT TIME ZONE 'UTC') FROM "users"`, nil)

	check(t, "at time zone oracle12", oracle.Default.Select(squill.AtTimeZone(usersID, "Europe/Warsaw")).From(users),
		`SELECT ("users"."id" AT TIME ZONE 'Europe/Warsaw') FROM "users"`, nil)

	check(t, "at time zone oracle11", oracle.V11.Select(squill.AtTimeZone(usersID, "UTC")).From(users),
		`SELECT ("users"."id" AT TIME ZONE 'UTC') FROM "users"`, nil)

	checkErr(t, "at time zone mysql", mysql.Default.Select(squill.AtTimeZone(usersID, "UTC")).From(users), squill.FeatureAtTimeZone)
	checkErr(t, "at time zone sqlite", sqlite.Default.Select(squill.AtTimeZone(usersID, "UTC")).From(users), squill.FeatureAtTimeZone)

	// The zone is rendered as an escaped SQL literal (Oracle requires a literal).
	check(t, "at time zone escaping", pg.Default.Select(squill.AtTimeZone(usersID, "UTC'X")).From(users),
		`SELECT ("users"."id" AT TIME ZONE 'UTC''X') FROM "users"`, nil)
	expectErrContains(t, "at time zone empty", pg.Default.Select(squill.AtTimeZone(usersID, "")).From(users),
		"requires a time zone")
}

func TestExtract(t *testing.T) {
	check(t, "extract pg", pg.Default.Select(squill.Extract(squill.ExtractYear, usersID)).From(users),
		`SELECT EXTRACT(YEAR FROM "users"."id") FROM "users"`, nil)

	check(t, "extract mysql", mysql.Default.Select(squill.Extract(squill.ExtractEpoch, usersID)).From(users),
		"SELECT EXTRACT(EPOCH FROM `users`.`id`) FROM `users`", nil)

	check(t, "extract oracle12", oracle.Default.Select(squill.Extract(squill.ExtractTimeZoneHr, usersID)).From(users),
		`SELECT EXTRACT(TIMEZONE_HOUR FROM "users"."id") FROM "users"`, nil)

	check(t, "extract oracle11", oracle.V11.Select(squill.Extract(squill.ExtractDayOfWeek, usersID)).From(users),
		`SELECT EXTRACT(DOW FROM "users"."id") FROM "users"`, nil)

	checkErr(t, "extract sqlite", sqlite.Default.Select(squill.Extract(squill.ExtractYear, usersID)).From(users), squill.FeatureExtract)

	expectErrContains(t, "extract invalid field", pg.Default.Select(squill.Extract(squill.ExtractField("DROP"), usersID)).From(users),
		"invalid field")
}

func TestIntervalValue(t *testing.T) {
	check(t, "interval pg", pg.Default.Select(squill.IntervalValue(1, squill.IntervalDay)).From(users),
		`SELECT INTERVAL '1' DAY FROM "users"`, nil)

	check(t, "interval oracle12", oracle.Default.Select(squill.IntervalValue(2, squill.IntervalHour)).From(users),
		`SELECT INTERVAL '2' HOUR FROM "users"`, nil)

	check(t, "interval oracle11", oracle.V11.Select(squill.IntervalValue(30, squill.IntervalMinute)).From(users),
		`SELECT INTERVAL '30' MINUTE FROM "users"`, nil)

	checkErr(t, "interval mysql", mysql.Default.Select(squill.IntervalValue(1, squill.IntervalDay)).From(users), squill.FeatureIntervalLiteral)
	checkErr(t, "interval sqlite", sqlite.Default.Select(squill.IntervalValue(1, squill.IntervalDay)).From(users), squill.FeatureIntervalLiteral)

	expectErrContains(t, "interval invalid unit", pg.Default.Select(squill.IntervalValue(1, squill.IntervalUnit("FORTNIGHT"))).From(users),
		"is not one of")
}

func TestUnaryAndBitwiseOperators(t *testing.T) {
	check(t, "unary and bitwise pg", pg.Default.Select(
		squill.Neg(ordersTotal),
		squill.BitAnd(usersID, usersID),
		squill.BitOr(usersID, usersID),
		squill.BitNot(usersID),
		squill.ShiftLeft(usersID, usersID),
		squill.ShiftRight(usersID, usersID),
		squill.BitXor(usersID, usersID),
	).From(users),
		`SELECT (-"orders"."total"), ("users"."id" & "users"."id"), ("users"."id" | "users"."id"), (~"users"."id"), ("users"."id" << "users"."id"), ("users"."id" >> "users"."id"), ("users"."id" # "users"."id") FROM "users"`, nil)

	check(t, "bitwise xor mysql", mysql.Default.Select(squill.BitXor(usersID, usersID)).From(users),
		"SELECT (`users`.`id` ^ `users`.`id`) FROM `users`", nil)

	check(t, "bitwise sqlite", sqlite.Default.Select(squill.BitAnd(usersID, usersID), squill.ShiftLeft(usersID, usersID)).From(users),
		`SELECT ("users"."id" & "users"."id"), ("users"."id" << "users"."id") FROM "users"`, nil)

	check(t, "neg oracle12", oracle.Default.Select(squill.Neg(ordersTotal)).From(orders),
		`SELECT (-"orders"."total") FROM "orders"`, nil)

	for _, d := range []squill.Dialect{squill.Oracle12, squill.Oracle11} {
		checkErr(t, "bitand "+d.Name(), squill.New(d).Select(squill.BitAnd(usersID, usersID)).From(users), squill.FeatureBitwise)
		checkErr(t, "bitnot "+d.Name(), squill.New(d).Select(squill.BitNot(usersID)).From(users), squill.FeatureBitwise)
	}
	checkErr(t, "xor sqlite", sqlite.Default.Select(squill.BitXor(usersID, usersID)).From(users), squill.FeatureBitwiseXor)
	checkErr(t, "xor oracle12", oracle.Default.Select(squill.BitXor(usersID, usersID)).From(users), squill.FeatureBitwiseXor)
	checkErr(t, "xor oracle11", oracle.V11.Select(squill.BitXor(usersID, usersID)).From(users), squill.FeatureBitwiseXor)
}

func TestExtraTypeMappings(t *testing.T) {
	ok := []struct {
		name  string
		typ   squill.Type
		want  map[string]string
		unset []string
	}{
		{
			name: "Time",
			typ:  squill.Time,
			want: map[string]string{"postgresql": "TIME", "mysql": "TIME", "sqlite": "TEXT"},
		},
		{
			name: "TimeTZ",
			typ:  squill.TimeTZ,
			want: map[string]string{"postgresql": "TIMETZ", "sqlite": "TEXT"},
		},
		{
			name: "Bit(8)",
			typ:  squill.Bit(8),
			want: map[string]string{"postgresql": "BIT(8)", "mysql": "BIT(8)"},
		},
		{
			name: "IntervalType",
			typ:  squill.IntervalType,
			want: map[string]string{
				"postgresql":    "INTERVAL",
				"oracle (12c+)": "INTERVAL DAY TO SECOND",
				"oracle (11g)":  "INTERVAL DAY TO SECOND",
			},
		},
	}
	for _, tc := range ok {
		for _, d := range squill.BuiltinDialects() {
			got, err := d.RenderType(tc.typ)
			want, supported := tc.want[d.Name()]
			if !supported {
				if err == nil {
					t.Errorf("%s on %s = %q, want unsupported", tc.name, d.Name(), got)
				}
				continue
			}
			if err != nil {
				t.Errorf("%s on %s: unexpected error: %v", tc.name, d.Name(), err)
				continue
			}
			if got != want {
				t.Errorf("%s on %s = %q, want %q", tc.name, d.Name(), got, want)
			}
		}
	}

	if _, err := squill.Postgres.RenderType(squill.Bit(0)); err == nil {
		t.Error("Bit(0) should be rejected")
	}
}

func TestUpsertTargetWhere(t *testing.T) {
	base := func(f *squill.DB) *squill.UpsertBuilder {
		return f.InsertInto(users).Columns("email", "active").Values("a@x", true).
			OnConflict("email").
			TargetWhere(squill.Existing[bool]("active").Eq(true))
	}

	check(t, "target where pg do update", base(pg.Default).DoUpdate("active"),
		`INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") WHERE "users"."active" = $3 DO UPDATE SET "active" = EXCLUDED."active"`,
		[]any{"a@x", true, true})

	check(t, "target where pg do nothing", base(pg.Default).DoNothing(),
		`INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") WHERE "users"."active" = $3 DO NOTHING`,
		[]any{"a@x", true, true})

	check(t, "target where sqlite", base(sqlite.Default).DoUpdate("active"),
		`INSERT INTO "users" ("email", "active") VALUES (?, ?) ON CONFLICT ("email") WHERE "users"."active" = ? DO UPDATE SET "active" = EXCLUDED."active"`,
		[]any{"a@x", true, true})

	checkErr(t, "target where mysql", base(mysql.Default).DoUpdate("active"), squill.FeatureUpsertTargetWhere)
	checkErr(t, "target where oracle12", base(oracle.Default).DoUpdate("active"), squill.FeatureUpsertTargetWhere)
	checkErr(t, "target where oracle11", base(oracle.V11).DoUpdate("active"), squill.FeatureUpsertTargetWhere)

	expectErrContains(t, "target where with constraint", pg.Default.
		InsertInto(users).Columns("email", "active").Values("a@x", true).
		OnConflict().OnConstraint("users_email_key").
		TargetWhere(squill.Existing[bool]("active").Eq(true)).
		DoUpdate("active"),
		"cannot be combined with OnConstraint")

	// Clone owns its targetWhere slice.
	original := base(pg.Default).DoUpdate("active")
	cloned := original.Clone()
	check(t, "target where clone original", original,
		`INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") WHERE "users"."active" = $3 DO UPDATE SET "active" = EXCLUDED."active"`,
		[]any{"a@x", true, true})
	check(t, "target where clone copy", cloned,
		`INSERT INTO "users" ("email", "active") VALUES ($1, $2) ON CONFLICT ("email") WHERE "users"."active" = $3 DO UPDATE SET "active" = EXCLUDED."active"`,
		[]any{"a@x", true, true})
}
