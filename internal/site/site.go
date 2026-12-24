// Package site builds the GitHub Pages site from live sources so the published
// HTML never has to be edited by hand:
//
//   - index.html    - landing hub: hero, snippet + feature cards and button
//     links to the sub pages (kept short; generated detail lives on sub pages)
//   - catalog.html  - per-construct progress, area/dialect tables, the dialect
//     support matrix, coverage cards, codegen maps and the backlog
//   - functions.html - function matrix cells from func_matrix.go, snippets and
//     harvested function inventories from catalog/functions/*.json
//   - examples.html - every runnable godoc example, extracted from the
//     repository's *_test.go files (code + asserted Output blocks)
//   - .nojekyll
//
// The Pages workflow runs tests with -coverprofile=coverage.out, generates the
// HTML coverage report, then calls this command before uploading the artifact.
//
// Local preview (from the repository root):
//
//	go test ./... -count=1 -coverprofile=coverage.out
//	go run ./cmd/site -out _site -coverage coverage.out
package site

import (
	"bufio"
	"bytes"
	"embed"
	"fmt"
	"html/template"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/denisaditya0/squill"
	"github.com/denisaditya0/squill/internal/catalog"
)

//go:embed templates/index.tmpl templates/catalog.tmpl templates/functions.tmpl templates/examples.tmpl
var templateFS embed.FS

// Templates keep a .tmpl extension so the repository tracks no .html files
// (only the generated Pages output is HTML; see .gitattributes/.gitignore).
var (
	indexTmpl     = template.Must(template.ParseFS(templateFS, "templates/index.tmpl"))
	catalogTmpl   = template.Must(template.ParseFS(templateFS, "templates/catalog.tmpl"))
	functionsTmpl = template.Must(template.ParseFS(templateFS, "templates/functions.tmpl"))
	examplesTmpl  = template.Must(template.ParseFS(templateFS, "templates/examples.tmpl"))
)

// ---------- coverage profile parsing ----------

type covCard struct {
	Name    string
	Covered int
	Total   int
	Percent float64
}

type coverageSummary struct {
	Cards []covCard
}

var coverLineRe = regexp.MustCompile(`^(.+):(\d+)\.(\d+),(\d+)\.(\d+)\s+(\d+)\s+(\d+)\s*$`)

type covTally struct{ covered, total int }

func covPercent(covered, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(covered) * 100 / float64(total)
}

// packageName maps a coverage.out file path (an import path such as
// github.com/denisaditya0/squill/exec/exec.go) to a display package name:
// "squill", "squill/exec", "squill/cmd/catalog", ...
func packageName(file, modulePath, base string) string {
	f := path.Clean(strings.ReplaceAll(file, `\`, "/"))
	prefix := modulePath + "/"
	if strings.HasPrefix(f, prefix) {
		dir := path.Dir(f[len(prefix):])
		if dir == "." {
			return base
		}
		return base + "/" + dir
	}
	return path.Dir(f)
}

// loadCoverage summarizes a Go coverage profile. A missing file returns
// (nil, nil) so local builds without coverage still produce the site.
func loadCoverage(file, modulePath, base string) (*coverageSummary, error) {
	f, err := os.Open(file)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	defer f.Close()

	byPkg := make(map[string]*covTally)
	pkgByFile := make(map[string]string, 256)
	var total covTally
	sc := bufio.NewScanner(f)
	lineNo := 0
	for sc.Scan() {
		lineNo++
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "mode:") {
			continue
		}
		m := coverLineRe.FindStringSubmatch(line)
		if m == nil {
			return nil, fmt.Errorf("%s:%d: cannot parse coverage line %q", file, lineNo, line)
		}
		stmts, err := strconv.Atoi(m[6])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: bad statement count: %v", file, lineNo, err)
		}
		count, err := strconv.Atoi(m[7])
		if err != nil {
			return nil, fmt.Errorf("%s:%d: bad execution count: %v", file, lineNo, err)
		}
		// A profile lists many blocks per file; resolve each file's package
		// once instead of re-splitting the path on every line.
		pkg, ok := pkgByFile[m[1]]
		if !ok {
			pkg = packageName(m[1], modulePath, base)
			pkgByFile[m[1]] = pkg
		}
		t := byPkg[pkg]
		if t == nil {
			t = &covTally{}
			byPkg[pkg] = t
		}
		t.total += stmts
		total.total += stmts
		if count > 0 {
			t.covered += stmts
			total.covered += stmts
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if total.total == 0 {
		return nil, fmt.Errorf("%s: coverage profile has no statements", file)
	}

	cards := []covCard{{
		Name: "all packages", Covered: total.covered, Total: total.total,
		Percent: covPercent(total.covered, total.total),
	}}
	// Curated to first-party packages with meaningful statement bodies; the
	// dialect wrappers (pg/mysql/oracle/sqlite) delegate to the root package and
	// are exercised through it, and cmd/site/internal/fakedriver carry no tests.
	for _, name := range []string{
		base,
		base + "/exec",
		base + "/gen",
		base + "/cmd/catalog",
		base + "/cmd/squill-gen",
		base + "/internal/catalog",
		base + "/internal/site",
	} {
		if t := byPkg[name]; t != nil && t.total > 0 {
			cards = append(cards, covCard{
				Name: name, Covered: t.covered, Total: t.total,
				Percent: covPercent(t.covered, t.total),
			})
		}
	}
	return &coverageSummary{Cards: cards}, nil
}

// ---------- page data ----------

type matrixCell struct {
	Label string
	Class string
}

type matrixRow struct {
	Feature string
	Cells   []matrixCell
}

type indexData struct {
	Report       catalog.Report
	FeatureCount int
	DialectCount int
}

type catalogData struct {
	catalog.Report
	DialectNames   []string
	Matrix         []matrixRow
	FeatureCount   int
	DialectCount   int
	HarvestedCount int
	Coverage       *coverageSummary
	Codegen        []catalog.CodegenMapSummary
	CodegenTypes   int
	CodegenDialect int
}

// buildMatrix derives the dialect support matrix from the runtime dialect
// definitions (features.go), so it can never go stale.
func buildMatrix() (dialects []string, rows []matrixRow) {
	builtins := squill.BuiltinDialects()
	for _, d := range builtins {
		dialects = append(dialects, d.Name())
	}
	for _, f := range squill.AllFeatures {
		row := matrixRow{Feature: string(f)}
		for _, d := range builtins {
			lvl := d.Support(f)
			class := "no"
			switch lvl {
			case squill.SupportNative:
				class = "yes"
			case squill.SupportEmulated:
				class = "emul"
			}
			row.Cells = append(row.Cells, matrixCell{Label: lvl.String(), Class: class})
		}
		rows = append(rows, row)
	}
	return dialects, rows
}

type functionMatrixCell struct {
	Label  string
	Class  string
	Detail string
}

type functionMatrixRow struct {
	Name  string
	Cells []functionMatrixCell
}

type functionsData struct {
	Dialects      []string
	Matrix        []functionMatrixRow
	Functions     []catalog.FunctionSummary
	FunctionCount int
	Harvested     int
	Report        catalog.Report
}

// buildFunctionMatrix derives the function-support matrix from the runtime
// matrix (func_matrix.go), the same way buildMatrix derives features.go.
func buildFunctionMatrix() (dialects []string, rows []functionMatrixRow) {
	matrix := squill.FunctionMatrix()
	for _, d := range matrix {
		dialects = append(dialects, d.Dialect)
	}
	for _, fn := range squill.AllFunctions {
		row := functionMatrixRow{Name: string(fn)}
		for _, d := range matrix {
			cell := d.Functions[fn]
			class := "no"
			switch cell.Level {
			case squill.SupportNative:
				class = "yes"
			case squill.SupportEmulated:
				class = "emul"
			}
			detail := cell.Level.String()
			if cell.Name != "" {
				detail += " · " + cell.Name
			}
			if cell.Reason != "" {
				detail += " — " + cell.Reason
			}
			if cell.Alternate != "" {
				detail += " (alternate: " + cell.Alternate + ")"
			}
			row.Cells = append(row.Cells, functionMatrixCell{
				Label:  cell.Level.String(),
				Class:  class,
				Detail: detail,
			})
		}
		rows = append(rows, row)
	}
	return dialects, rows
}

func moduleInfo(root string) (modulePath, base string, err error) {
	data, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		return "", "", err
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			modulePath = strings.TrimSpace(strings.TrimPrefix(line, "module "))
			modulePath = strings.Trim(modulePath, `"`)
			if i := strings.IndexByte(modulePath, ' '); i >= 0 {
				modulePath = modulePath[:i]
			}
			if modulePath != "" {
				return modulePath, path.Base(modulePath), nil
			}
		}
	}
	return "", "", fmt.Errorf("%s: no module directive found", filepath.Join(root, "go.mod"))
}

func render(t *template.Template, name string, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, name, data); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Run builds index.html, catalog.html and .nojekyll into outDir from root's
// features.go, catalog/ data and coverage profile (covPath relative to root;
// empty skips coverage cards). Progress is summarized on w.
func Run(root, outDir, covPath string, w io.Writer) error {
	c, err := catalog.Load(root)
	if err != nil {
		return err
	}
	fns, err := catalog.LoadFunctions(root, c)
	if err != nil {
		return err
	}
	maps, err := catalog.LoadCodegenMaps(root, c)
	if err != nil {
		return err
	}
	rep := catalog.BuildReport(c, fns)

	modulePath, base, err := moduleInfo(root)
	if err != nil {
		return err
	}

	var cov *coverageSummary
	if covPath != "" {
		p := covPath
		if !filepath.IsAbs(p) {
			p = filepath.Join(root, p)
		}
		cov, err = loadCoverage(p, modulePath, base)
		if err != nil {
			return err
		}
		if cov == nil {
			fmt.Fprintf(w, "note: coverage profile %s not found; coverage cards omitted\n", covPath)
		}
	}

	dialects, matrix := buildMatrix()
	functionDialects, functionMatrix := buildFunctionMatrix()
	harvested := 0
	for _, f := range fns {
		if f.Harvested {
			harvested++
		}
	}
	codegenTypes := 0
	for _, m := range maps {
		codegenTypes += m.Count
	}
	data := indexData{
		Report:       rep,
		FeatureCount: len(squill.AllFeatures),
		DialectCount: len(dialects),
	}
	catData := catalogData{
		Report:         rep,
		DialectNames:   dialects,
		Matrix:         matrix,
		FeatureCount:   len(squill.AllFeatures),
		DialectCount:   len(dialects),
		HarvestedCount: harvested,
		Coverage:       cov,
		Codegen:        maps,
		CodegenTypes:   codegenTypes,
		CodegenDialect: len(maps),
	}
	fnData := functionsData{
		Dialects:      functionDialects,
		Matrix:        functionMatrix,
		Functions:     rep.Functions,
		FunctionCount: len(squill.AllFunctions),
		Harvested:     harvested,
		Report:        rep,
	}

	indexHTML, err := render(indexTmpl, "index.tmpl", data)
	if err != nil {
		return fmt.Errorf("render index.html: %w", err)
	}
	catalogHTML, err := render(catalogTmpl, "catalog.tmpl", catData)
	if err != nil {
		return fmt.Errorf("render catalog.html: %w", err)
	}
	functionsHTML, err := render(functionsTmpl, "functions.tmpl", fnData)
	if err != nil {
		return fmt.Errorf("render functions.html: %w", err)
	}
	groups, err := extractExamples(root)
	if err != nil {
		return fmt.Errorf("extract examples: %w", err)
	}
	examplesHTML, err := render(examplesTmpl, "examples.tmpl", struct{ Groups []exampleGroup }{Groups: groups})
	if err != nil {
		return fmt.Errorf("render examples.html: %w", err)
	}

	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	files := []struct {
		name string
		data []byte
	}{
		{"index.html", indexHTML},
		{"catalog.html", catalogHTML},
		{"functions.html", functionsHTML},
		{"examples.html", examplesHTML},
		{".nojekyll", []byte{}},
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(outDir, f.name), f.data, 0o644); err != nil {
			return err
		}
	}
	fmt.Fprintf(w, "site: constructs %d/%d implemented (%.1f%%), %d planned; %d dialects; %d function snapshots harvested\n",
		rep.Implemented, rep.Total, rep.Percent, rep.Planned, len(dialects), harvested)
	if cov != nil {
		for _, card := range cov.Cards {
			fmt.Fprintf(w, "  coverage %-16s %.1f%% (%d/%d)\n", card.Name, card.Percent, card.Covered, card.Total)
		}
	}
	fmt.Fprintf(w, "wrote %s (index.html, catalog.html, functions.html, examples.html, .nojekyll)\n", outDir)
	return nil
}
