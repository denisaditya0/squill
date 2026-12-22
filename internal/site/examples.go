package site

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// exampleDoc is one runnable godoc example extracted from the repository's
// *_test.go files. Extraction is textual (go/parser + token offsets); example
// code is never executed while building the site, so the pages stay a pure
// function of the checked-in sources.
type exampleDoc struct {
	Package string // squill, pg, mysql, sqlite, oracle, exec
	File    string // example_test.go
	Name    string // ExampleSelectBuilder_Clone
	Title   string // SelectBuilder.Clone
	Code    string // function source (gofmt'd in the repository)
	Output  string // expected "// Output:" text; empty when the example has none
}

// exampleGroup is one package's examples, in source order.
type exampleGroup struct {
	Package  string
	Examples []exampleDoc
}

// exampleSource maps a directory with *_test.go examples to its display
// package name.
type exampleSource struct {
	Dir     string
	Package string
}

// exampleSources lists the packages that ship runnable examples, in site order.
var exampleSources = []exampleSource{
	{"", "squill"},
	{"pg", "pg"},
	{"mysql", "mysql"},
	{"sqlite", "sqlite"},
	{"oracle", "oracle"},
	{"exec", "exec"},
	{"internal/codegen", "codegen"},
}

// extractExamples parses every *_test.go file under root, so examples can be
// grouped by concern (example_test.go, examples_ddl_test.go, ...) while still
// publishing to one package section. Files are visited in sorted order and
// declarations in source order, which keeps the generated page deterministic.
// Missing packages are skipped, so a minimal checkout (or the site unit-test
// fixture) still builds.
func extractExamples(root string) ([]exampleGroup, error) {
	var groups []exampleGroup
	for _, src := range exampleSources {
		files, err := filepath.Glob(filepath.Join(root, src.Dir, "*_test.go"))
		if err != nil {
			return nil, err
		}
		sort.Strings(files)
		var docs []exampleDoc
		for _, file := range files {
			data, err := os.ReadFile(file)
			if err != nil {
				return nil, err
			}
			parsed, err := parseExampleFile(file, data)
			if err != nil {
				return nil, err
			}
			for i := range parsed {
				parsed[i].File = filepath.Base(file)
			}
			docs = append(docs, parsed...)
		}
		if len(docs) == 0 {
			continue
		}
		for i := range docs {
			docs[i].Package = src.Package
		}
		groups = append(groups, exampleGroup{Package: src.Package, Examples: docs})
	}
	return groups, nil
}

// parseExampleFile returns the Example functions in name order of appearance.
func parseExampleFile(file string, data []byte) ([]exampleDoc, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, data, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	var docs []exampleDoc
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || !strings.HasPrefix(fn.Name.Name, "Example") {
			continue
		}
		code, output := splitExample(string(data[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset]))
		docs = append(docs, exampleDoc{
			Name:   fn.Name.Name,
			Title:  exampleTitle(fn.Name.Name),
			Code:   code,
			Output: output,
		})
	}
	return docs, nil
}

// exampleTitle turns a godoc example name into its documentation anchor:
// ExampleSelectBuilder_Clone -> SelectBuilder.Clone, ExampleTIn -> TIn.
func exampleTitle(name string) string {
	rest := strings.TrimPrefix(name, "Example")
	if rest == "" {
		return "package example"
	}
	return strings.ReplaceAll(rest, "_", ".")
}

// splitExample separates the trailing "// Output:" comment block from the
// function body so the page shows the code once and the expected output in its
// own block. Example outputs are asserted by go test, so this is exactly what
// users see in godoc.
func splitExample(code string) (body, output string) {
	lines := strings.Split(code, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != "// Output:" {
			continue
		}
		var out []string
		end := len(lines)
		for j := i + 1; j < len(lines); j++ {
			trimmed := strings.TrimSpace(lines[j])
			if !strings.HasPrefix(trimmed, "//") {
				end = j
				break
			}
			out = append(out, strings.TrimPrefix(strings.TrimPrefix(trimmed, "//"), " "))
		}
		kept := append(append([]string(nil), lines[:i]...), lines[end:]...)
		return strings.TrimRight(strings.Join(kept, "\n"), "\n"), strings.Join(out, "\n")
	}
	return code, ""
}
