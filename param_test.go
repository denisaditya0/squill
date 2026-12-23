package squill_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/mysql"
	"github.com/denisaditya0/squill/pg"
)

func TestParamReusesWithinStatement(t *testing.T) {
	p := squill.Param(int64(5))

	pgSQL, pgArgs, err := pg.Default.Select(usersID).From(users).
		Where(squill.Or(usersID.LtExpr(p), usersID.GtExpr(p))).ToSQL()
	if err != nil {
		t.Fatalf("pg: %v", err)
	}
	if !strings.Contains(pgSQL, `"users"."id" < $1 OR "users"."id" > $1`) || len(pgArgs) != 1 || pgArgs[0] != int64(5) {
		t.Errorf("pg reuse = %q args %#v", pgSQL, pgArgs)
	}

	// Positional placeholders cannot be reused: bind again, same SQL meaning.
	mySQL, myArgs, err := mysql.Default.Select(usersID).From(users).
		Where(squill.Or(usersID.LtExpr(p), usersID.GtExpr(p))).ToSQL()
	if err != nil {
		t.Fatalf("mysql: %v", err)
	}
	if !strings.Contains(mySQL, "`users`.`id` < ? OR `users`.`id` > ?") || len(myArgs) != 2 {
		t.Errorf("mysql re-bind = %q args %#v", mySQL, myArgs)
	}
}

func TestParamReuseAcrossSubquery(t *testing.T) {
	p := squill.Param(int64(5))
	q := pg.Default.Select(usersID).From(users).
		Where(usersID.GtExpr(p),
			usersID.InQuery(pg.Default.Select(ordersUserID).From(orders).
				Where(ordersTotal.LtExpr(p))))
	sql, args, err := q.ToSQL()
	if err != nil {
		t.Fatalf("subquery: %v", err)
	}
	if !strings.Contains(sql, `> $1`) || !strings.Contains(sql, `< $1`) {
		t.Errorf("placeholder numbering did not reuse across the subquery: %s", sql)
	}
	if len(args) != 1 {
		t.Errorf("args = %#v, want one shared value", args)
	}
}

func TestParamIsPerRender(t *testing.T) {
	p := squill.Param(int64(7))
	q1 := pg.Default.Select(usersID).From(users).Where(usersID.EqExpr(p))
	q2 := pg.Default.Select(usersID).From(users).Where(usersID.EqExpr(p))
	for i, q := range []query{q1, q2} {
		sql, args, err := q.ToSQL()
		if err != nil {
			t.Fatalf("render %d: %v", i, err)
		}
		if !strings.Contains(sql, "$1") || len(args) != 1 {
			t.Errorf("render %d = %q args %#v; reuse must not leak between renders", i, sql, args)
		}
	}
}

// A shared Param is read-only during render; statements may be rendered
// concurrently (also exercised by the -race CI run).
func TestParamConcurrentRenders(t *testing.T) {
	p := squill.Param(int64(3))
	stmt := pg.Default.Select(usersID).From(users).
		Where(squill.Or(usersID.LtExpr(p), usersID.GtExpr(p)))
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, args, err := stmt.ToSQL(); err != nil || len(args) != 1 {
				t.Errorf("concurrent render: args %#v err %v", args, err)
			}
		}()
	}
	wg.Wait()
}
