// Command squill-lint performs static analysis / linting on squill-built SQL.
// It is a zero-dependency (or optional golang.org/x/tools) tool that reports
// findings about scope/ambiguity, redundant escape hatches, typed DML/API
// alternatives, and schema/tag consistency — all driven by the capability
// manifest (features.go + func_matrix.go) without any runtime dependencies.

package main

import (
	"fmt"
	"io"
	"os"

	"github.com/denisaditya0/squill/sqimport"
)

const version = "0.3.0"

func readAll(r io.Reader) ([]byte, error) {
	return io.ReadAll(r)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s [file|-]\n", os.Args[0])
		os.Exit(1)
	}

	path := os.Args[1]
	var data []byte
	var err error

	if path == "-" || path == "" {
		data, err = readAll(os.Stdin)
	} else {
		f, err := os.Open(path)
		if err != nil {
			fmt.Fprintf(os.Stderr, "open %s: %v\n", path, err)
			os.Exit(1)
		}
		data, err = readAll(f)
		f.Close()
		if err != nil {
			fmt.Fprintf(os.Stderr, "open %s: %v\n", path, err)
			os.Exit(1)
		}
	}

	// Simple script-level advisories for now — expand with rule set later.
	reps, err := sqimport.AdviseAll(sqimport.PostgreSQL, data)
	if err != nil {
		fmt.Fprintf(os.Stderr, "advise: %v\n", err)
		os.Exit(1)
	}

	if len(reps) == 0 {
		fmt.Println("no statements found")
		os.Exit(0)
	}

	for _, rep := range reps {
		if rep.Blocked {
			fmt.Printf("BLOCKED: %s -> %s\n", rep.Statement, rep.Target)
			for _, f := range rep.Findings {
				fmt.Printf("  - %s\n", f.String())
			}
			continue
		}
		if !rep.Portable {
			fmt.Printf("FINDINGS: %s -> %s\n", rep.Statement, rep.Target)
			for _, f := range rep.Findings {
				fmt.Printf("  - %s\n", f.String())
			}
			continue
		}
		fmt.Printf("PORTABLE: %s -> %s\n", rep.Statement, rep.Target)
	}
}
