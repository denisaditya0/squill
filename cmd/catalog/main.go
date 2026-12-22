// Command catalog validates catalog/constructs.json and prints implementation
// progress. The GitHub Pages dashboard (index/catalog/coverage) is generated
// automatically by cmd/site in the Pages workflow.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/denisaditya0/squill/internal/catalog"
)

func main() {
	os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr))
}

// execute is main without the process exit, so flag handling and the failure
// exit code can be tested.
func execute(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("catalog", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "repository root (contains catalog/)")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if err := run(*root, stdout); err != nil {
		fmt.Fprintln(stderr, "catalog:", err)
		return 1
	}
	return 0
}

func run(root string, w io.Writer) error {
	c, err := catalog.Load(root)
	if err != nil {
		return err
	}
	fns, err := catalog.LoadFunctions(root, c)
	if err != nil {
		return err
	}
	types, err := catalog.LoadTypes(root, c)
	if err != nil {
		return err
	}
	maps, err := catalog.LoadCodegenMaps(root, c)
	if err != nil {
		return err
	}
	r := catalog.BuildReport(c, fns)
	fmt.Fprintf(w, "constructs: %d/%d implemented (%.1f%%), %d planned\n", r.Implemented, r.Total, r.Percent, r.Planned)
	for _, d := range r.Dialects {
		fmt.Fprintf(w, "  %-12s %d/%d implemented (%.1f%%), %d planned\n", d.ID, d.Implemented, d.Total, d.Percent, d.Planned)
	}
	for _, f := range r.Functions {
		if f.Harvested {
			fmt.Fprintf(w, "  functions %-8s %d harvested (%s)\n", f.Dialect, f.Count, f.Source)
		} else {
			fmt.Fprintf(w, "  functions %-8s not harvested\n", f.Dialect)
		}
	}
	for _, t := range types {
		if t.Harvested {
			fmt.Fprintf(w, "  types     %-8s %d harvested (%s)\n", t.Dialect, t.Count, t.Source)
		} else {
			fmt.Fprintf(w, "  types     %-8s not harvested\n", t.Dialect)
		}
	}
	for _, m := range maps {
		if m.Defined {
			fmt.Fprintf(w, "  codegen   %-8s %d types mapped (%s)\n", m.Dialect, m.Count, m.File)
		} else {
			fmt.Fprintf(w, "  codegen   %-8s not defined\n", m.Dialect)
		}
	}
	return nil
}
