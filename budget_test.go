package squill_test

import (
	"math"
	"strings"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

func int64Range(n int) []int64 {
	vals := make([]int64, n)
	for i := range vals {
		vals[i] = int64(i + 1)
	}
	return vals
}

// Oracle caps one IN list at 1,000 expressions; the other built-in dialects
// have no list cap. The check is render-time and fails closed.
func TestInListBudgetFailsClosed(t *testing.T) {
	oracle := squill.New(squill.Oracle12)
	over := oracle.Select(usersID).From(users).Where(usersID.In(int64Range(1001)...))
	expectErrContains(t, "oracle over budget", over, "1000")
	expectErrContains(t, "oracle names the remedy", over, "InChunked")

	// Exactly the budget is allowed and unchanged.
	if _, args, err := oracle.Select(usersID).From(users).
		Where(usersID.In(int64Range(1000)...)).ToSQL(); err != nil {
		t.Fatalf("1000-element IN list must be allowed: %v", err)
	} else if len(args) != 1000 {
		t.Fatalf("args = %d, want 1000", len(args))
	}

	for _, f := range factories() {
		if strings.HasPrefix(f.name, "oracle") {
			continue
		}
		q := f.db.Select(usersID).From(users).Where(usersID.In(int64Range(1001)...))
		if _, args, err := q.ToSQL(); err != nil {
			t.Errorf("%s: 1001-element IN list must be allowed: %v", f.name, err)
		} else if len(args) != 1001 {
			t.Errorf("%s: args = %d, want 1001", f.name, len(args))
		}
	}
}

// An IN subquery is not an expression list, so the list budget does not apply.
func TestInQueryIsNotListBudgeted(t *testing.T) {
	oracle := squill.New(squill.Oracle12)
	q := oracle.Select(usersID).From(users).
		Where(usersID.InQuery(oracle.Select(ordersID).From(orders)))
	if _, _, err := q.ToSQL(); err != nil {
		t.Fatalf("IN (subquery) must not be list-budgeted: %v", err)
	}
}

func TestInChunkedSplitsOnListBudget(t *testing.T) {
	vals := int64Range(2500)
	oracle := squill.New(squill.Oracle12)
	sql, args, err := oracle.Select(usersID).From(users).Where(usersID.InChunked(vals...)).ToSQL()
	if err != nil {
		t.Fatalf("InChunked: %v", err)
	}
	if n := strings.Count(sql, " IN ("); n != 3 {
		t.Errorf("expected 3 chunked lists (1000+1000+500), got %d: %s", n, sql)
	}
	if n := strings.Count(sql, " OR "); n != 2 {
		t.Errorf("expected 2 OR separators, got %d: %s", n, sql)
	}
	if !strings.HasPrefix(sql, `SELECT "users"."id" FROM "users" WHERE ("users"."id" IN (`) {
		t.Errorf("chunked list must be parenthesised: %s", sql)
	}
	if len(args) != 2500 {
		t.Fatalf("args = %d, want 2500", len(args))
	}
	// Chunks must stay in order and keep placeholder numbering continuous.
	if args[0] != int64(1) || args[999] != int64(1000) || args[1000] != int64(1001) || args[2499] != int64(2500) {
		t.Errorf("chunk ordering changed: first=%v 1000th=%v 1001st=%v last=%v",
			args[0], args[999], args[1000], args[2499])
	}
	if !strings.Contains(sql, ":1000)") || !strings.Contains(sql, ":2500)") {
		t.Errorf("placeholder numbering is not continuous: %s", sql)
	}
}

// Without a list budget the chunked form must render exactly like In, so the
// helper is safe to use unconditionally.
func TestInChunkedMatchesInWithoutBudget(t *testing.T) {
	vals := int64Range(2500)
	pgDB := squill.New(squill.Postgres)
	plain, plainArgs, err := pgDB.Select(usersID).From(users).Where(usersID.In(vals...)).ToSQL()
	if err != nil {
		t.Fatalf("In: %v", err)
	}
	chunked, chunkedArgs, err := pgDB.Select(usersID).From(users).Where(usersID.InChunked(vals...)).ToSQL()
	if err != nil {
		t.Fatalf("InChunked: %v", err)
	}
	if plain != chunked {
		t.Errorf("uncapped dialect must render one list\n In:        %s\n InChunked: %s", plain, chunked)
	}
	if len(chunkedArgs) != len(plainArgs) {
		t.Errorf("args = %d, want %d", len(chunkedArgs), len(plainArgs))
	}
}

func TestInChunkedEdgeCases(t *testing.T) {
	oracle := squill.New(squill.Oracle12)

	// Empty input keeps In's always-false shape.
	check(t, "empty", oracle.Select(usersID).From(users).Where(usersID.InChunked()),
		`SELECT "users"."id" FROM "users" WHERE 1 = 0`, nil)

	// One full chunk renders the plain form.
	one, oneArgs, err := oracle.Select(usersID).From(users).Where(usersID.InChunked(int64Range(1000)...)).ToSQL()
	if err != nil {
		t.Fatalf("one chunk: %v", err)
	}
	if strings.Contains(one, " OR ") || len(oneArgs) != 1000 {
		t.Errorf("one chunk must not be split: %s", one)
	}

	// Eight chunks is the documented ceiling; a ninth fails closed.
	if _, _, err := oracle.Select(usersID).From(users).
		Where(usersID.InChunked(int64Range(8000)...)).ToSQL(); err != nil {
		t.Fatalf("8 chunks must be allowed: %v", err)
	}
	expectErrContains(t, "ceiling", oracle.Select(usersID).From(users).
		Where(usersID.InChunked(int64Range(8001)...)), "ceiling")
}

// The bind budget is statement-wide: every bind counts, including nested
// subqueries and emulated predicates. SQLite declares the smallest built-in cap.
func TestStatementBindBudgetFailsClosed(t *testing.T) {
	sqliteDB := squill.New(squill.SQLite)
	ins := sqliteDB.InsertInto(users).Columns("id", "email")
	for i := 0; i < 16384; i++ { // 32,768 binds, over SQLite's 32,766
		ins.Values(int64(i), "a@example.com")
	}
	expectErrContains(t, "sqlite", ins, "32766")
	expectErrContains(t, "sqlite count", ins, "32768")

	// The same statement fits PostgreSQL's 65,535 and renders.
	pgDB := squill.New(squill.Postgres)
	pgIns := pgDB.InsertInto(users).Columns("id", "email")
	for i := 0; i < 16384; i++ {
		pgIns.Values(int64(i), "a@example.com")
	}
	if _, args, err := pgIns.ToSQL(); err != nil {
		t.Fatalf("postgres 32,768 binds must fit: %v", err)
	} else if len(args) != 32768 {
		t.Errorf("args = %d, want 32768", len(args))
	}
}

func TestInsertChunkedDerivesChunkSize(t *testing.T) {
	sqliteDB := squill.New(squill.SQLite)
	b := sqliteDB.InsertInto(users).Columns("id", "email")
	for i := 0; i < 4; i++ {
		b.Values(int64(i), "a@example.com")
	}
	// 32,766 / 2 values per row = 16,383 rows per statement.
	stmts, err := b.Chunked(0)
	if err != nil {
		t.Fatalf("Chunked(0): %v", err)
	}
	if len(stmts) != 1 {
		t.Fatalf("4 rows must fit one derived chunk, got %d statements", len(stmts))
	}
}

func TestInsertChunkedSplitsRows(t *testing.T) {
	sqliteDB := squill.New(squill.SQLite)
	b := sqliteDB.InsertInto(users).Columns("id", "email")
	for i := 0; i < 4; i++ {
		b.Values(int64(i), "a@example.com")
	}
	stmts, err := b.Chunked(3)
	if err != nil {
		t.Fatalf("Chunked(3): %v", err)
	}
	if len(stmts) != 2 {
		t.Fatalf("4 rows at 3 per statement = 2 statements, got %d", len(stmts))
	}
	first, firstArgs, err := stmts[0].ToSQL()
	if err != nil {
		t.Fatalf("statement 0: %v", err)
	}
	second, secondArgs, err := stmts[1].ToSQL()
	if err != nil {
		t.Fatalf("statement 1: %v", err)
	}
	if len(firstArgs) != 6 || len(secondArgs) != 2 {
		t.Errorf("args = %d then %d, want 6 then 2", len(firstArgs), len(secondArgs))
	}
	if !strings.HasPrefix(second, `INSERT INTO "users" ("id", "email") VALUES (`) {
		t.Errorf("each chunk must repeat the column list: %s", second)
	}
	if n := strings.Count(first, "), ("); n != 2 {
		t.Errorf("first chunk must carry 3 rows: %s", first)
	}
	if strings.Count(second, "), (") != 0 {
		t.Errorf("second chunk must carry 1 row: %s", second)
	}
	// The receiver must not be mutated by chunking.
	if got, _, err := b.ToSQL(); err != nil {
		t.Fatalf("original builder: %v", err)
	} else if !strings.Contains(got, "), (") || strings.Count(got, "?, ?") != 4 {
		t.Errorf("Chunked mutated the original builder: %s", got)
	}
}

func TestInsertChunkedRejectsOverBudgetChunk(t *testing.T) {
	sqliteDB := squill.New(squill.SQLite)
	b := sqliteDB.InsertInto(users).Columns("id", "email").
		Values(int64(1), "a@example.com").Values(int64(2), "b@example.com")
	// 16,384 rows x 2 values = 32,768 binds, over the 32,766 budget; the largest
	// legal chunk is 16,383 rows.
	_, err := b.Chunked(16384)
	if err == nil {
		t.Fatal("expected an over-budget chunk to fail closed")
	}
	for _, want := range []string{"32766", "16383"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %v, want substring %q", err, want)
		}
	}
}

func TestInsertChunkedRefusesUnsafeShapes(t *testing.T) {
	pgDB := squill.New(squill.Postgres)
	row := func() *squill.InsertBuilder {
		return pgDB.InsertInto(users).Columns("id").Values(int64(1))
	}
	withCTE := row().With(pgDB.With("recent", pgDB.Select(usersID).From(users)))
	cases := []struct {
		name string
		b    *squill.InsertBuilder
		want string
	}{
		{"returning", row().Returning(usersID), "RETURNING"},
		{"with", withCTE, "WITH clause"},
		{"from select", pgDB.InsertInto(users).Columns("id").
			FromSelect(pgDB.Select(usersID).From(users)), "FromSelect"},
		{"default values", pgDB.InsertInto(users).DefaultValues(), "DefaultValues"},
		{"no rows", pgDB.InsertInto(users).Columns("id"), "at least one Values row"},
		{"width mismatch", pgDB.InsertInto(users).Columns("id", "email").
			Values(int64(1)), "1 values but 2 columns"},
	}
	for _, tc := range cases {
		_, err := tc.b.Chunked(1)
		if err == nil {
			t.Errorf("%s: expected an error", tc.name)
			continue
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: error = %v, want substring %q", tc.name, err, tc.want)
		}
	}
}

// A custom dialect declares no bind budget, so deriving a chunk size must fail
func TestInsertChunkedChunksDoNotAliasSource(t *testing.T) {
	ib := pg.Default.InsertInto(users).Columns("email").
		Values("a@x").Values("b@x").Values("c@x")
	chunks, err := ib.Chunked(2)
	if err != nil {
		t.Fatalf("Chunked: %v", err)
	}
	if len(chunks) != 2 {
		t.Fatalf("chunks = %d, want 2", len(chunks))
	}
	// Appending to a chunk must not overwrite the source or the next chunk.
	chunks[0].(*squill.InsertBuilder).Values("d@x")
	check(t, "chunked source unchanged", ib,
		`INSERT INTO "users" ("email") VALUES ($1), ($2), ($3)`,
		[]any{"a@x", "b@x", "c@x"})
	check(t, "chunked second unchanged", chunks[1],
		`INSERT INTO "users" ("email") VALUES ($1)`, []any{"c@x"})
}

// closed instead of guessing, while an explicit chunk size still works.
func TestInsertChunkedRequiresExplicitSizeWithoutBudget(t *testing.T) {
	d := customDialect(t, map[squill.Feature]squill.SupportLevel{
		squill.FeatureMultiRowInsert: squill.SupportNative,
	})
	db := squill.New(d)
	b := db.InsertInto(users).Columns("id").Values(int64(1)).Values(int64(2))
	if _, err := b.Chunked(0); err == nil || !strings.Contains(err.Error(), "explicit rowsPerChunk") {
		t.Fatalf("Chunked(0) on an uncapped dialect = %v, want an explicit-size error", err)
	}
	stmts, err := b.Chunked(1)
	if err != nil {
		t.Fatalf("Chunked(1): %v", err)
	}
	if len(stmts) != 2 {
		t.Fatalf("2 rows at 1 per statement = 2 statements, got %d", len(stmts))
	}
	// An absurd explicit chunk must stay one statement, not overflow a capacity
	// or loop bound: the uncapped dialect accepts any size.
	if stmts, err := b.Chunked(math.MaxInt); err != nil {
		t.Fatalf("Chunked(math.MaxInt): %v", err)
	} else if len(stmts) != 1 {
		t.Fatalf("Chunked(math.MaxInt) = %d statements, want 1", len(stmts))
	}
}
