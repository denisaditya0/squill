package squill_test

import (
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/pg"
	"github.com/denisaditya0/squill/sqlite"
)

// The corpus (docs/sql-corpus.md) once labelled four statements `fragment` or
// `raw` because no node seemed to cover them. Probing the API showed all four
// render from existing nodes, so these tests pin the rendering and keep the doc
// honest: a statement here is a supported shape, not a known gap. If one stops
// rendering, the doc row goes back to `fragment`/`raw` in the same change.

// P4: an interval built from a value - `($1 || ' days')::interval` - is
// Op + Cast, not Raw.
func TestCorpusPostgresDynamicInterval(t *testing.T) {
	nodes := squill.T("nodes")
	q := pg.Default.Select(
		squill.Cast[time.Time](squill.Op(squill.Val("3"), "||", " days"), "interval"),
	).From(nodes)

	check(t, "P4 dynamic interval", q,
		`SELECT CAST(($1 || $2) AS interval) FROM "nodes"`,
		[]any{"3", " days"})
}

// P4b: the idiomatic form when the count is code-level.
func TestCorpusPostgresIntervalArithmetic(t *testing.T) {
	nodes := squill.T("nodes")
	q := pg.Default.Select(squill.SubInterval(pg.Now(), 3, squill.IntervalDay)).From(nodes)

	check(t, "P4b interval arithmetic", q,
		`SELECT (now() - INTERVAL '3' DAY) FROM "nodes"`,
		nil)
}

// P8: the recursive step's `depth + 1` leaf is typed arithmetic, so the CTE is
// fully expressible end to end.
func TestCorpusPostgresRecursiveDepthLeaf(t *testing.T) {
	tree := squill.T("tree")
	depth := squill.NewField[int64](tree, "depth")

	check(t, "P8 recursive depth leaf", pg.Default.Select(squill.Add(depth, squill.Val[int64](1))).From(tree),
		`SELECT ("tree"."depth" + $1) FROM "tree"`,
		[]any{int64(1)})
}

// P12: a data-modifying CTE. DB.With takes any statement, so the UPDATE ...
// RETURNING body is a node, not RawSQL.
func TestCorpusPostgresDataModifyingCTE(t *testing.T) {
	jobs := squill.T("jobs")
	events := squill.T("events")
	id := squill.NewField[int64](jobs, "id")

	moved := pg.Default.With("moved",
		pg.Default.Update(jobs).Set("state", "done").Where(id.Eq(int64(1))).Returning("id"),
	)
	q := pg.Default.InsertInto(events).Columns("job_id").
		FromSelect(pg.Default.Select(squill.C("id")).From(moved.Ref())).
		With(moved)

	check(t, "P12 data-modifying CTE", q,
		`WITH "moved" AS (UPDATE "jobs" SET "state" = $1 WHERE "jobs"."id" = $2 RETURNING id) `+
			`INSERT INTO "events" ("job_id") SELECT "id" FROM "moved"`,
		[]any{"done", int64(1)})
}

// S4: SQLite has no interval type, but its datetime() modifiers are ordinary
// string arguments, so Func is a legitimate render - not Raw. sqlite.Ago builds
// the same call from a count and a unit.
func TestCorpusSQLiteDatetimeModifier(t *testing.T) {
	check(t, "S4 sqlite datetime", sqlite.Default.Select(
		squill.Func[time.Time]("datetime", "now", "-35 minutes"),
	), "SELECT datetime(?, ?)", []any{"now", "-35 minutes"})

	check(t, "S4 sqlite ago", sqlite.Default.Select(
		sqlite.Ago(35, squill.IntervalMinute),
	), "SELECT datetime('now', '-35 minutes')", nil)
}
