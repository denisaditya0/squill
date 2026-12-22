package squill_test

import (
	"reflect"
	"sync"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
)

// TestConcurrentRenderSameBuilder: a fully built statement is immutable for
// rendering; ToSQL must be safe from many goroutines (one ctx per call).
func TestConcurrentRenderSameBuilder(t *testing.T) {
	base := pg.Default.Select(usersID, squill.CountStar()).
		From(users).
		InnerJoin(orders, ordersUserID.EqField(usersID)).
		Where(usersActive.Eq(true)).
		GroupBy(usersActive).
		Having(squill.CountStar().Gt(int64(1))).
		OrderBy(squill.Desc(usersID)).
		Limit(10).
		ForUpdate()

	wantSQL, wantArgs, err := base.ToSQL()
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 64; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sql, args, err := base.ToSQL()
			if err != nil {
				errs <- "render error: " + err.Error()
				return
			}
			if sql != wantSQL || !reflect.DeepEqual(args, wantArgs) {
				errs <- "render mismatch"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}

// TestConcurrentClonesAreIndependent: Clone must copy clause slices, so
// extending clones in parallel cannot leak into each other or the base.
func TestConcurrentClonesAreIndependent(t *testing.T) {
	base := pg.Default.Select(usersID).From(users).Where(usersActive.Eq(true))
	baseSQL, baseArgs, err := base.ToSQL()
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 64; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			q := base.Clone().Where(usersID.Eq(int64(i))).OrderBy(squill.Asc(usersID)).Limit(uint64(i + 1))
			sql, args, err := q.ToSQL()
			if err != nil {
				errs <- "clone render error: " + err.Error()
				return
			}
			if len(args) != 2 || args[1] != int64(i) {
				errs <- "clone args leaked"
				return
			}
			if sql == baseSQL {
				errs <- "clone did not extend"
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}

	// The base must render exactly as before any clones were extended.
	sql, args, err := base.ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	if sql != baseSQL || !reflect.DeepEqual(args, baseArgs) {
		t.Errorf("base mutated by concurrent clones:\n got %s %v\nwant %s %v", sql, args, baseSQL, baseArgs)
	}
}

// TestConcurrentSharedExpression: expression nodes are configured once and
// then rendered read-only from different dialects concurrently.
func TestConcurrentSharedExpression(t *testing.T) {
	running := squill.As(squill.Sum(ordersTotal).Over(
		squill.PartitionBy(ordersUserID),
		squill.OrderBy(squill.Asc(ordersID)),
		squill.RowsBetween(squill.UnboundedPreceding(), squill.CurrentRow()),
	), "running")

	dialects := []squill.Dialect{squill.Postgres, squill.MySQL}
	want := make([]string, len(dialects))
	for i, d := range dialects {
		sql, _, err := squill.New(d).Select(ordersID, running).From(orders).ToSQL()
		if err != nil {
			t.Fatal(err)
		}
		want[i] = sql
	}

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 64; i++ {
		i := i
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := dialects[i%len(dialects)]
			sql, _, err := squill.New(d).Select(ordersID, running).From(orders).ToSQL()
			if err != nil {
				errs <- "shared expression error: " + err.Error()
				return
			}
			if sql != want[i%len(dialects)] {
				errs <- "shared expression mismatch on " + d.Name()
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}
}
