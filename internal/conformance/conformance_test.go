package conformance

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/denisaditya0/squill"
)

func TestRenderIsDeterministicAndInlined(t *testing.T) {
	for _, e := range Engines() {
		first, want, err := Render(e)
		if err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
		second, want2, err := Render(e)
		if err != nil {
			t.Fatalf("%s: second render: %v", e.Name, err)
		}
		if first != second || want != want2 {
			t.Fatalf("%s: render is not deterministic", e.Name)
		}
		cases := Cases()
		if got := strings.Count(want, "\n"); got != len(cases) {
			t.Errorf("%s: %d markers for %d cases", e.Name, got, len(cases))
		}
		for _, c := range cases {
			if !strings.Contains(first, "ok:"+c.Name) || !strings.Contains(first, "FAIL:"+c.Name) {
				t.Errorf("%s: script has no markers for case %s", e.Name, c.Name)
			}
			if !strings.Contains(want, "ok:"+c.Name) {
				t.Errorf("%s: expected markers are missing case %s", e.Name, c.Name)
			}
		}
		// Every bound value must be inlined before the script reaches a client.
		if strings.Contains(first, "?") || strings.Contains(first, "$1") {
			t.Errorf("%s: script still contains a placeholder", e.Name)
		}
	}
}

// The committed marker lists are what the workflow diffs against, so a case
// added without updating them fails here rather than in CI.
func TestCommittedExpectedMarkersMatch(t *testing.T) {
	for _, e := range Engines() {
		_, want, err := Render(e)
		if err != nil {
			t.Fatalf("%s: %v", e.Name, err)
		}
		path := filepath.Join("..", "..", "testdata", "conformance", e.Name+".expected")
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%s: %v (regenerate with `go run ./cmd/conformance -out _conformance`)", e.Name, err)
		}
		if string(got) != want {
			t.Errorf("%s: %s does not match the case list\n got:\n%s\nwant:\n%s", e.Name, path, got, want)
		}
	}
}

func TestInlineArgs(t *testing.T) {
	pg := squill.New(squill.Postgres)
	my := squill.New(squill.MySQL)
	words := squill.T("words")
	name := squill.NewField[string](words, "name")

	pgSQL, pgArgs, err := pg.Select(name).From(words).Where(name.Eq("o'brien")).ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	got, err := inlineArgs(pg.Dialect(), pgSQL, pgArgs)
	if err != nil {
		t.Fatalf("postgres inline: %v", err)
	}
	if !strings.Contains(got, `WHERE "words"."name" = 'o''brien'`) || strings.Contains(got, "$1") {
		t.Errorf("postgres inline = %s", got)
	}

	mySQL, myArgs, err := my.Select(name).From(words).Where(name.Eq(`a\b'c`)).ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	got, err = inlineArgs(my.Dialect(), mySQL, myArgs)
	if err != nil {
		t.Fatalf("mysql inline: %v", err)
	}
	if !strings.Contains(got, `= 'a\\b''c'`) || strings.Contains(got, "?") {
		t.Errorf("mysql inline = %s", got)
	}

	// A literal '?' from Raw's '??' escape is not a placeholder.
	raw, rawArgs, err := pg.RawSQL("SELECT ?? AS q, ? AS v", 1).ToSQL()
	if err != nil {
		t.Fatal(err)
	}
	got, err = inlineArgs(pg.Dialect(), raw, rawArgs)
	if err != nil {
		t.Fatalf("raw inline: %v", err)
	}
	if got != "SELECT ? AS q, 1 AS v" {
		t.Errorf("raw inline = %q", got)
	}

	// Unused and out-of-range arguments are errors, not silent SQL.
	if _, err := inlineArgs(pg.Dialect(), "SELECT 1", []any{int64(1)}); err == nil {
		t.Error("expected unused-argument error")
	}
	if _, err := inlineArgs(pg.Dialect(), "SELECT $2", []any{int64(1), int64(2)}); err == nil {
		t.Error("expected an error for an argument with no placeholder")
	}
}

func TestLiteralFailsClosed(t *testing.T) {
	d := squill.Postgres
	if got, err := Literal(d, int64(-7)); err != nil || got != "-7" {
		t.Errorf("int64 = %q, %v", got, err)
	}
	if got, err := Literal(d, nil); err != nil || got != "NULL" {
		t.Errorf("nil = %q, %v", got, err)
	}
	bad := []any{
		"nul\x00byte",
		true,
		time.Now(),
		[]byte("x"),
	}
	for _, v := range bad {
		if _, err := Literal(d, v); err == nil {
			t.Errorf("%T must fail closed", v)
		}
	}
}

func TestLiteralNumbers(t *testing.T) {
	d := squill.Postgres
	cases := []struct {
		v    any
		want string
	}{
		{int(3), "3"},
		{int8(-8), "-8"},
		{int16(16), "16"},
		{int32(-32), "-32"},
		{int64(64), "64"},
		{uint(7), "7"},
		{uint8(8), "8"},
		{uint16(16), "16"},
		{uint32(32), "32"},
		{uint64(64), "64"},
		{float32(1.5), "1.5"},
		{float64(-2.25), "-2.25"},
	}
	for _, tc := range cases {
		got, err := Literal(d, tc.v)
		if err != nil || got != tc.want {
			t.Errorf("Literal(%T %v) = %q, %v; want %q", tc.v, tc.v, got, err, tc.want)
		}
	}
}

func TestInlineArgsEdges(t *testing.T) {
	pg := squill.New(squill.Postgres)
	oracle := squill.New(squill.Oracle12)
	my := squill.New(squill.MySQL)

	// Numbered placeholders are read by number, not by position, and every
	// argument must be used at least once.
	if got, err := inlineArgs(oracle.Dialect(), "SELECT :2, :1", []any{int64(1), int64(2)}); err != nil || got != "SELECT 2, 1" {
		t.Errorf("numbered out of order = %q, %v", got, err)
	}
	if _, err := inlineArgs(oracle.Dialect(), "SELECT :1", []any{int64(1), int64(2)}); err == nil {
		t.Error("expected an error for an unused numbered argument")
	}
	if _, err := inlineArgs(oracle.Dialect(), "SELECT :3", []any{int64(1), int64(2)}); err == nil {
		t.Error("expected an error for an out-of-range placeholder")
	}
	// A bare prefix with no digits is not a placeholder; the argument stays unused.
	if _, err := inlineArgs(pg.Dialect(), "SELECT $ AS x", []any{int64(1)}); err == nil {
		t.Error("expected an unused-argument error for a bare $")
	}
	// More placeholders than arguments fails instead of emitting a stray marker.
	if _, err := inlineArgs(my.Dialect(), "SELECT ?, ?", []any{int64(1)}); err == nil {
		t.Error("expected a missing-argument error")
	}
}

func TestEmbedRawFailsClosed(t *testing.T) {
	pg := squill.New(squill.Postgres)
	if _, err := embedRaw(nil); err == nil {
		t.Error("expected an error for a nil statement")
	}
	// Values without a safe dialect literal must fail closed, not leak SQL.
	if _, err := embedRaw(pg.RawSQL("SELECT ?", time.Now())); err == nil {
		t.Error("expected an error for an unrenderable literal value")
	}
	// An empty statement is a generator bug, not a silently empty script line.
	if _, err := embedRaw(pg.RawSQL("")); err == nil {
		t.Error("expected an error for empty rendered SQL")
	}
	if got, err := embedRaw(pg.RawSQL("SELECT ?", int64(2))); err != nil || got != "SELECT 2" {
		t.Errorf("embedRaw(raw) = %q, %v", got, err)
	}
}

func TestExpectIDsRawError(t *testing.T) {
	pg := squill.New(squill.Postgres)
	if _, err := expectIDsRaw(pg, pg.RawSQL("SELECT ?", time.Now())); err == nil {
		t.Error("expected the literal-render error to propagate")
	}
}

func TestEmbedPropagatesRenderErrors(t *testing.T) {
	pg := squill.New(squill.Postgres)
	// Raw with more args than placeholders is a render error, not SQL.
	if _, err := embed(pg.Dialect(), pg.RawSQL("SELECT 1", 1)); err == nil {
		t.Error("expected the render error to propagate")
	}
}

func TestExpectIDsWithoutEntries(t *testing.T) {
	pg := squill.New(squill.Postgres)
	words := squill.T("w")
	id := squill.NewField[int64](words, "id")
	parts, err := expectIDs(pg, pg.Select(id).From(words))
	if err != nil {
		t.Fatalf("expectIDs: %v", err)
	}
	if len(parts) != 1 || strings.Contains(parts[0], "NOT IN") {
		t.Errorf("an empty id list must only assert the count: %q", parts)
	}
}
