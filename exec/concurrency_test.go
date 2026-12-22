package exec_test

import (
	"context"
	"sync"
	"testing"

	sqlexec "github.com/denisaditya0/squill/exec"
	"github.com/denisaditya0/squill/pg"
)

// TestStmtCacheConcurrent exercises the prepared-statement cache from many
// goroutines. It is meant to run under -race: the fake driver records calls
// behind a mutex, and StmtCache must turn concurrent callers into exactly one
// prepare per distinct SQL text.
func TestStmtCacheConcurrent(t *testing.T) {
	ctx := context.Background()
	db, _ := openFake(t)
	src := &countingRunner{DB: db}
	cache := sqlexec.NewStmtCache(src)
	defer cache.Close()

	stmt := pg.Select(usersID).From(users)

	var wg sync.WaitGroup
	errs := make(chan string, 64)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if _, err := sqlexec.Exec(ctx, cache, stmt); err != nil {
					errs <- err.Error()
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Error(e)
	}

	if got := src.count(); got != 1 {
		t.Errorf("cache prepares = %d, want exactly 1 (concurrent callers must share one prepare)", got)
	}
}
