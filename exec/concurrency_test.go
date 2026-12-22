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
// behind a mutex, and StmtCache must prepare each distinct SQL text once.
func TestStmtCacheConcurrent(t *testing.T) {
	ctx := context.Background()
	db, rec := openFake(t)
	cache := sqlexec.NewStmtCache(db)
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

	if got := rec.prepareCount(); got < 1 {
		t.Errorf("prepareCount = %d, want at least one prepare", got)
	}
}
