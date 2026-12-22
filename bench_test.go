package squill_test

import (
	"fmt"
	"strconv"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/oracle"
	"github.com/denisaditya0/squill/pg"
)

var (
	benchSQL  string
	benchArgs []any
)

// benchRender measures ToSQL on a pre-built statement. Builders are not mutated
// by ToSQL, so the same query can be rendered on every iteration.
func benchRender(b *testing.B, q query) {
	b.Helper()
	b.ReportAllocs()
	// Warm up once (regex/type paths, buffer growth) and validate the query.
	if _, _, err := q.ToSQL(); err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s, args, err := q.ToSQL()
		if err != nil {
			b.Fatal(err)
		}
		benchSQL, benchArgs = s, args
	}
}

func BenchmarkSelectSimplePG(b *testing.B) {
	benchRender(b, pg.Default.Select(usersID, usersName).From(users).Where(usersEmail.Eq("a@b.c")))
}

func BenchmarkSelectSimpleMySQL(b *testing.B) {
	benchRender(b, mysql.Default.Select(usersID, usersName).From(users).Where(usersEmail.Eq("a@b.c")))
}

func BenchmarkSelectSimpleOracle12(b *testing.B) {
	benchRender(b, oracle.Default.Select(usersID, usersName).From(users).Where(usersEmail.Eq("a@b.c")))
}

func BenchmarkSelectWideAliasedJoinPG(b *testing.B) {
	cols := make([]any, 0, 12)
	for i := 0; i < 12; i++ {
		f := squill.As(squill.NewField[int64](users, fmt.Sprintf("col_%d", i)), fmt.Sprintf("c%d", i))
		cols = append(cols, f)
	}
	q := pg.Default.Select(cols...).From(users).
		LeftJoin(orders, ordersUserID.EqField(usersID)).
		Where(usersActive.Eq(true), ordersTotal.Gt(int64(100))).
		OrderBy(squill.Desc(usersID)).
		Limit(25).Offset(50)
	benchRender(b, q)
}

func BenchmarkSelectPaginatedPG(b *testing.B) {
	benchRender(b, pg.Default.Select(usersID, usersName).From(users).Where(usersActive.Eq(true)).Limit(20).Offset(40))
}

func BenchmarkSelectPaginatedOracle11(b *testing.B) {
	benchRender(b, oracle.V11.Select(usersID, usersName).From(users).OrderBy(squill.Asc(usersID)).Limit(20).Offset(40))
}

func BenchmarkInsert100RowsPG(b *testing.B) {
	ins := pg.Default.InsertInto(users).Columns("id", "name", "email")
	for i := 0; i < 100; i++ {
		ins.Values(int64(i), fmt.Sprintf("name-%d", i), fmt.Sprintf("u%d@example.com", i))
	}
	benchRender(b, ins)
}

func BenchmarkInsert100RowsMySQL(b *testing.B) {
	ins := mysql.Default.InsertInto(users).Columns("id", "name", "email")
	for i := 0; i < 100; i++ {
		ins.Values(int64(i), fmt.Sprintf("name-%d", i), fmt.Sprintf("u%d@example.com", i))
	}
	benchRender(b, ins)
}

func BenchmarkOracleMergeUpsert10Rows(b *testing.B) {
	up := oracle.Default.InsertInto(users).Columns("email", "name")
	for i := 0; i < 10; i++ {
		up.Values(fmt.Sprintf("u%d@example.com", i), fmt.Sprintf("name-%d", i))
	}
	up.OnConflict("email").DoUpdate("name")
	benchRender(b, up)
}

func BenchmarkINList100PG(b *testing.B) {
	vals := make([]int64, 100)
	for i := range vals {
		vals[i] = int64(i)
	}
	benchRender(b, pg.Default.Select(usersID).From(users).Where(usersID.In(vals...)))
}

func BenchmarkINList100MySQL(b *testing.B) {
	vals := make([]int64, 100)
	for i := range vals {
		vals[i] = int64(i)
	}
	benchRender(b, mysql.Default.Select(usersID).From(users).Where(usersID.In(vals...)))
}

func BenchmarkRawStatementPG(b *testing.B) {
	benchRender(b, pg.Default.RawSQL("SELECT id, name FROM users WHERE active = ? AND score > ? ORDER BY id", true, 10))
}

func BenchmarkRawWhereChunkedPG(b *testing.B) {
	benchRender(b, pg.Default.Select(usersID).From(users).Where(squill.Raw("meta->>'k' = ? AND tags ?? ?", "x", "y")))
}

func BenchmarkStringAggPG(b *testing.B) {
	benchRender(b, pg.Default.Select(squill.StringAgg(usersName, ",").OrderBy(usersID)).From(users))
}

func BenchmarkValues10x3PG(b *testing.B) {
	rows := make([][]any, 10)
	for i := range rows {
		rows[i] = []any{int64(i), "n" + strconv.Itoa(i), true}
	}
	benchRender(b, pg.Default.Values(rows...))
}

func BenchmarkUnion3BranchesPG(b *testing.B) {
	sub := func() *squill.SelectBuilder {
		return pg.Default.Select(usersID).From(users).Where(usersActive.Eq(true))
	}
	benchRender(b, pg.Default.Union(sub()).UnionAll(sub()).UnionAll(sub()).OrderBy(squill.Asc(usersID)).Limit(10))
}

// Clone copies a built statement. Builders are reusable, so this covers the
// copy path rather than a render.
func BenchmarkSelectClonePG(b *testing.B) {
	base := pg.Default.Select(usersID, usersName).From(users).
		LeftJoin(orders, ordersUserID.EqField(usersID)).
		Where(usersActive.Eq(true), ordersTotal.Gt(int64(100))).
		GroupBy(usersID).OrderBy(squill.Desc(usersID)).Limit(20).Offset(5)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if c := base.Clone(); c == nil {
			b.Fatal("Clone returned nil")
		}
	}
}

// Deep And/Or nesting exercises flattenConds rather than a flat condition list.
func BenchmarkDeepAndOrPG(b *testing.B) {
	q := pg.Default.Select(usersID).From(users).
		Where(squill.And(
			usersActive.Eq(true),
			squill.Or(
				usersEmail.Eq("a@b.c"),
				squill.And(
					ordersTotal.Gt(int64(10)),
					squill.Or(usersName.Eq("bob"), usersName.Eq("alice")),
					squill.Not(ordersTotal.Lt(int64(0))),
				),
			),
			squill.Or(usersID.In(int64(1), int64(2), int64(3))),
		))
	benchRender(b, q)
}

// CTE + named window in one statement: nested node rendering rather than a
// single flat SELECT.
func BenchmarkCTEWindowPG(b *testing.B) {
	cte := pg.Default.With("active_users",
		pg.Default.Select(usersID, usersName, usersActive).From(users).Where(usersActive.Eq(true))).
		Materialized()
	w := squill.Window("w", squill.PartitionBy(usersActive), squill.OrderBy(squill.Desc(usersID)))
	q := pg.Default.
		Select(cte.Ref().Col("id"), squill.RowNumber().OverNamed("w")).
		From(cte.Ref()).With(cte).Window(w).
		OrderBy(squill.Desc(usersID))
	benchRender(b, q)
}
