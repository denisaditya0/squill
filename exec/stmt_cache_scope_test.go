package exec_test

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

// countingRunner counts calls StmtCache makes to PrepareContext. The fake
// driver's own counter is not equivalent: database/sql re-prepares a *sql.Stmt
// once per pooled connection, so the driver can see several prepares for one
// cache entry.
type countingRunner struct {
	*sql.DB
	mu sync.Mutex
	n  int
}

func (c *countingRunner) PrepareContext(ctx context.Context, query string) (*sql.Stmt, error) {
	c.mu.Lock()
	c.n++
	c.mu.Unlock()
	return c.DB.PrepareContext(ctx, query)
}

func (c *countingRunner) count() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.n
}

func TestStmtCachePreparesDistinctKeysIndependently(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	src := &countingRunner{DB: db}
	cache := sqlexec.NewStmtCache(src)
	defer cache.Close()

	slow := pg.Select(usersID).From("slow_one")
	fast := pg.Select(usersID).From(users)

	started, release := rec.blockPrepare("slow_one")
	defer release()

	slowDone := make(chan error, 1)
	go func() { _, err := sqlexec.Exec(ctx, cache, slow); slowDone <- err }()

	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("slow prepare never reached the driver")
	}

	// A blocked prepare must not block a different statement.
	fastDone := make(chan error, 1)
	go func() { _, err := sqlexec.Exec(ctx, cache, fast); fastDone <- err }()

	select {
	case err := <-fastDone:
		if err != nil {
			t.Fatalf("distinct key Exec: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("distinct key was serialised behind an unrelated prepare")
	}

	release()
	if err := <-slowDone; err != nil {
		t.Fatalf("gated Exec: %v", err)
	}
	if got := src.count(); got != 2 {
		t.Errorf("cache prepares = %d, want 2 (one per distinct key)", got)
	}
}

func TestStmtCacheWaiterHonoursContext(t *testing.T) {
	db, rec := openFake(t)
	cache := sqlexec.NewStmtCache(db)
	defer cache.Close()

	stmt := pg.Select(usersID).From("slow_one")
	started, release := rec.blockPrepare("slow_one")
	defer release()

	go func() { _, _ = sqlexec.Exec(context.Background(), cache, stmt) }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("prepare never reached the driver")
	}

	// A second caller for the same SQL waits on the in-flight prepare and must
	// return as soon as its own context is done, not when the driver frees up.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan error, 1)
	go func() { _, err := sqlexec.Exec(ctx, cache, stmt); done <- err }()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("waiter error = %v, want context.Canceled", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("waiter ignored its cancelled context")
	}
	release()
}

func TestStmtCacheCloseDuringPrepare(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cache := sqlexec.NewStmtCache(db)

	stmt := pg.Select(usersID).From("slow_one")
	started, release := rec.blockPrepare("slow_one")

	done := make(chan error, 1)
	go func() { _, err := sqlexec.Exec(ctx, cache, stmt); done <- err }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("prepare never reached the driver")
	}

	before := rec.stmtCloseCount()
	if err := cache.Close(); err != nil {
		t.Fatalf("Close while preparing: %v", err)
	}
	release()

	select {
	case err := <-done:
		if !errors.Is(err, sqlexec.ErrStmtCacheClosed) {
			t.Fatalf("Exec during Close error = %v, want ErrStmtCacheClosed", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Exec never returned")
	}

	// The statement prepared after Close must not leak.
	if got := rec.stmtCloseCount() - before; got != 1 {
		t.Errorf("statements closed after Close = %d, want 1", got)
	}
	if n := cache.Len(); n != 0 {
		t.Errorf("cache Len after Close = %d, want 0", n)
	}
}

func TestStmtCacheLimitEvictsOldest(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	src := &countingRunner{DB: db}
	cache := sqlexec.NewStmtCacheLimit(src, 2)
	defer cache.Close()

	first := pg.Select(usersID).From("t_one")
	second := pg.Select(usersID).From("t_two")
	third := pg.Select(usersID).From("t_three")
	for _, stmt := range []squill.Statement{first, second} {
		if _, err := sqlexec.Exec(ctx, cache, stmt); err != nil {
			t.Fatalf("warm-up Exec: %v", err)
		}
	}
	if n := cache.Len(); n != 2 {
		t.Fatalf("Len = %d, want 2", n)
	}
	closes := rec.stmtCloseCount()

	if _, err := sqlexec.Exec(ctx, cache, third); err != nil {
		t.Fatalf("third Exec: %v", err)
	}
	if n := cache.Len(); n != 2 {
		t.Errorf("Len after eviction = %d, want 2", n)
	}
	if got := rec.stmtCloseCount() - closes; got != 1 {
		t.Errorf("evicted statements closed = %d, want 1", got)
	}

	// The evicted key re-prepares instead of handing back a closed statement.
	prepares := src.count()
	if _, err := sqlexec.Exec(ctx, cache, first); err != nil {
		t.Fatalf("Exec evicted key: %v", err)
	}
	if got := src.count() - prepares; got != 1 {
		t.Errorf("prepares for evicted key = %d, want 1", got)
	}
}
