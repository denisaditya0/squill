package oracle_test

import (
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/oracle"
)

// TestToDate pins the shape: the value is bound, the format model is a literal,
// so the statement text matches hand-written SQL.
func TestToDate(t *testing.T) {
	tbl := squill.T("accounts")
	id := squill.NewUnqualifiedField[string]("id")

	sql, args, err := oracle.Default.Update(tbl).
		Set("starts_on", oracle.ToDate("2026-02-01", "YYYY-MM-DD")).
		Where(id.Eq("a1")).
		ToSQL()
	if err != nil {
		t.Fatalf("ToSQL: %v", err)
	}
	const want = `UPDATE "accounts" SET "starts_on" = TO_DATE(:1, 'YYYY-MM-DD') WHERE "id" = :2`
	if sql != want {
		t.Errorf("got:\n  %s\nwant:\n  %s", sql, want)
	}
	if len(args) != 2 || args[0] != "2026-02-01" {
		t.Errorf("args = %v, want the value then the where value", args)
	}
}

// TestToDateRejectsUnsafeFormat: the model is inlined, so a quote or any other
// punctuation outside the allowlist must fail at render instead of breaking out
// of the literal.
func TestToDateRejectsUnsafeFormat(t *testing.T) {
	for _, bad := range []string{"", "YYYY-MM-DD'", "YYYY' OR 1=1 --", "YYYY\nMM", `YYYY"MM`} {
		t.Run(bad, func(t *testing.T) {
			stmt := oracle.Default.Select(oracle.ToDate(time.Now(), bad)).From(squill.T("t"))
			if _, _, err := stmt.ToSQL(); err == nil {
				t.Fatalf("format %q rendered; want an error", bad)
			}
		})
	}
	if !oracle.ValidDateFormat("YYYY-MM-DD HH24:MI:SS") {
		t.Error("a real Oracle model should validate")
	}
}

// TestToDateErrorIsReadable keeps the fail-closed message useful: it must name
// the rejecting helper, not surface as a generic render failure.
func TestToDateErrorIsReadable(t *testing.T) {
	stmt := oracle.Default.Select(oracle.ToDate("x", "bad'Format")).From(squill.T("t"))
	_, _, err := stmt.ToSQL()
	if err == nil || !strings.Contains(err.Error(), "oracle.ToDate") {
		t.Errorf("err = %v, want it to name oracle.ToDate", err)
	}
}
