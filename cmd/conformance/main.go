// Command conformance renders the semantic conformance scripts executed by the
// Conformance workflow against real engines.
//
// The main module has no database driver: CI installs psql/mysql/sqlite3, runs
// the generated script and diffs the "ok:<case>" markers against
// testdata/conformance/<engine>.expected. Output is generated, never committed.
//
//	go run ./cmd/conformance -out _conformance
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/denisaditya0/squill/internal/conformance"
)

func main() {
	out := flag.String("out", "_conformance", "directory for the generated scripts")
	flag.Parse()
	if err := run(*out); err != nil {
		fmt.Fprintln(os.Stderr, "conformance:", err)
		os.Exit(1)
	}
}

func run(dir string) error {
	if err := os.MkdirAll(filepath.Join(dir, "expected"), 0o755); err != nil {
		return err
	}
	for _, e := range conformance.Engines() {
		script, expected, err := conformance.Render(e)
		if err != nil {
			return fmt.Errorf("%s: %w", e.Name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name+".sql"), []byte(script), 0o644); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(dir, "expected", e.Name+".expected"), []byte(expected), 0o644); err != nil {
			return err
		}
		fmt.Printf("%s: %d script byte(s), %d expected marker(s)\n", e.Name, len(script), countLines(expected))
	}
	return nil
}

func countLines(s string) int {
	n := 0
	for _, r := range s {
		if r == '\n' {
			n++
		}
	}
	return n
}
