// Command site builds the GitHub Pages site (index.html, catalog.html,
// functions.html, examples.html, .nojekyll) into -out. The implementation lives
// in internal/site so the logic is not importable outside this module; see
// internal/site for details.
//
// Usage (from the repository root):
//
//	go test ./... -count=1 -coverprofile=coverage.out
//	go run ./cmd/site -out _site -coverage coverage.out
package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/denisaditya0/squill/internal/site"
)

func main() {
	root := flag.String("root", ".", "repository root (contains go.mod, catalog/, features.go)")
	out := flag.String("out", "_site", "output directory for generated site files")
	cov := flag.String("coverage", "coverage.out", "coverage profile path (relative to root); empty or missing skips coverage cards")
	flag.Parse()
	if err := site.Run(*root, *out, *cov, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "site:", err)
		os.Exit(1)
	}
}
