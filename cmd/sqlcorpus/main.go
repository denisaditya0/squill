// Command sqlcorpus harvests the database engines' own regression suites into a
// local reference corpus plus two reports: the construct gap report (what the
// catalog still lacks and how often the engines use it) and reference.md (one
// engine-tested statement per construct).
//
// The output is a local build artifact. It is gitignored on purpose: the MySQL
// suite is GPL, and the corpus is regenerable from the upstream repositories
// (or a local checkout via -src).
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/denisaditya0/squill/internal/sqlcorpus"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run is main without the process exit, so flag handling and the failure exit
// code can be tested.
func run(argv []string, out, errOut io.Writer) int {
	fs := flag.NewFlagSet("sqlcorpus", flag.ContinueOnError)
	fs.SetOutput(errOut)
	root := fs.String("root", ".", "repository root (holds catalog/constructs.json)")
	src := fs.String("src", "", "local checkout of the engines (empty: download and cache)")
	outDir := fs.String("out", filepath.Join("testdata", "sql", "reference"), "output directory (gitignored)")
	cache := fs.String("cache", "", "download cache (default <out>/.cache)")
	dialects := fs.String("dialect", "", "comma-separated dialect filter (postgresql,sqlite,mysql)")
	max := fs.Int("max", 0, "cap statements per upstream file (0 = no cap)")
	strict := fs.Bool("strict", false, "fail when an upstream file is missing")
	noReport := fs.Bool("no-report", false, "skip gap-report.md")
	noReference := fs.Bool("no-reference", false, "skip reference.md")
	quiet := fs.Bool("quiet", false, "only print the summary")
	list := fs.Bool("list", false, "print the source registry and exit")

	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *list {
		for _, s := range sqlcorpus.Sources {
			fmt.Fprintf(out, "%-12s %-20s %2d files  %s\n", s.Dialect, s.Suite, len(s.Files), s.License)
		}
		return 0
	}

	logf := func(string, ...any) {}
	if !*quiet {
		logf = func(format string, a ...any) { fmt.Fprintf(out, format+"\n", a...) }
	}

	cfg := sqlcorpus.Config{
		Root:          *root,
		SrcRoot:       *src,
		OutDir:        *outDir,
		CacheDir:      *cache,
		Log:           logf,
		Dialects:      splitList(*dialects),
		MaxStatements: *max,
		Strict:        *strict,
		Report:        !*noReport,
		Reference:     !*noReference,
	}
	stats, err := sqlcorpus.Run(cfg)
	if err != nil {
		fmt.Fprintln(errOut, "sqlcorpus:", err)
		return 1
	}

	fmt.Fprintf(out, "harvested %d statements from %d files (%d dropped as duplicates or over the cap) into %s\n",
		stats.Statements, stats.Files, stats.Duplicates, *outDir)
	if stats.Skipped > 0 {
		fmt.Fprintf(out, "skipped %d missing upstream file(s) (use -strict to fail)\n", stats.Skipped)
	}
	var reports []string
	if !*noReport {
		reports = append(reports, "gap-report.md")
	}
	if !*noReference {
		reports = append(reports, "reference.md")
	}
	if len(reports) > 0 {
		fmt.Fprintf(out, "reports: %s\n", strings.Join(reports, ", "))
	}
	return 0
}

func splitList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	var out []string
	for _, part := range strings.Split(s, ",") {
		if p := strings.TrimSpace(part); p != "" {
			out = append(out, p)
		}
	}
	return out
}
