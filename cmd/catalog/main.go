// Command catalog validates catalog/constructs.json and prints implementation
// progress. The GitHub Pages dashboard (index/catalog/coverage) is generated
// automatically by cmd/site in the Pages workflow.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/denisaditya0/squill/internal/catalog"
)

func main() {
	root := flag.String("root", ".", "repository root (contains catalog/)")
	flag.Parse()
	if err := run(*root, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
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
