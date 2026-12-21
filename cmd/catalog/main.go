// Command catalog validates catalog/constructs.json, summarizes implementation
// progress for the squill SQL surface, and renders docs/catalog.html.
//
// Usage (from the repository root):
//
//	go run ./cmd/catalog           # write docs/catalog.html and print a summary
//	go run ./cmd/catalog -check    # exit non-zero if docs/catalog.html is stale
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

const (
	statusImplemented = "implemented"
	statusPlanned     = "planned"
)

// areaOrder controls the display/backlog ordering. Unknown areas are appended
// alphabetically after these.
var areaOrder = []string{
	"select", "insert", "update", "delete", "set-ops", "cte", "predicates",
	"expressions", "functions", "aggregates", "window", "raw", "ddl", "exec",
}

type dialect struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type rawConstruct struct {
	ID       string          `json:"id"`
	Area     string          `json:"area"`
	Kind     string          `json:"kind"`
	Node     string          `json:"node"`
	Status   string          `json:"status"`
	Dialects json.RawMessage `json:"dialects"`
}

type construct struct {
	ID       string
	Area     string
	Kind     string
	Node     string
	Status   string
	Dialects []string
}

type rawCatalog struct {
	Version    int            `json:"version"`
	Note       string         `json:"note"`
	Dialects   []dialect      `json:"dialects"`
	Constructs []rawConstruct `json:"constructs"`
}

type catalog struct {
	Version    int
	Note       string
	Dialects   []dialect
	Constructs []construct
	dialectIDs map[string]bool
}

func parseDialects(raw json.RawMessage, dialects []dialect) ([]string, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return nil, errors.New("missing dialects")
	}
	var s string
	if err := json.Unmarshal(trimmed, &s); err == nil {
		if s != "all" {
			return nil, fmt.Errorf(`dialects string must be "all", got %q`, s)
		}
		out := make([]string, len(dialects))
		for i, d := range dialects {
			out[i] = d.ID
		}
		return out, nil
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil {
		return nil, fmt.Errorf(`dialects must be "all" or a list of dialect ids: %v`, err)
	}
	if len(list) == 0 {
		return nil, errors.New("dialects list is empty")
	}
	return list, nil
}

func loadCatalog(root string) (*catalog, error) {
	path := filepath.Join(root, "catalog", "constructs.json")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var raw rawCatalog
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if raw.Version != 1 {
		return nil, fmt.Errorf("%s: unsupported version %d (want 1)", path, raw.Version)
	}
	if len(raw.Dialects) == 0 {
		return nil, fmt.Errorf("%s: no dialects declared", path)
	}
	c := &catalog{
		Version:    raw.Version,
		Note:       raw.Note,
		Dialects:   raw.Dialects,
		dialectIDs: make(map[string]bool, len(raw.Dialects)),
	}
	for _, d := range raw.Dialects {
		if d.ID == "" || d.Name == "" {
			return nil, fmt.Errorf("%s: dialect with empty id/name", path)
		}
		if c.dialectIDs[d.ID] {
			return nil, fmt.Errorf("%s: duplicate dialect %q", path, d.ID)
		}
		c.dialectIDs[d.ID] = true
	}

	seen := make(map[string]bool, len(raw.Constructs))
	var problems []string
	for _, rc := range raw.Constructs {
		if rc.ID == "" {
			problems = append(problems, "construct with empty id")
			continue
		}
		if seen[rc.ID] {
			problems = append(problems, fmt.Sprintf("duplicate construct id %q", rc.ID))
		}
		seen[rc.ID] = true
		if rc.Area == "" {
			problems = append(problems, fmt.Sprintf("%s: empty area", rc.ID))
		}
		if rc.Kind == "" {
			problems = append(problems, fmt.Sprintf("%s: empty kind", rc.ID))
		}
		if rc.Node == "" {
			problems = append(problems, fmt.Sprintf("%s: empty node", rc.ID))
		}
		if rc.Status != statusImplemented && rc.Status != statusPlanned {
			problems = append(problems, fmt.Sprintf("%s: invalid status %q (want %q or %q)", rc.ID, rc.Status, statusImplemented, statusPlanned))
		}
		ds, err := parseDialects(rc.Dialects, raw.Dialects)
		if err != nil {
			problems = append(problems, fmt.Sprintf("%s: %v", rc.ID, err))
			continue
		}
		for _, id := range ds {
			if !c.dialectIDs[id] {
				problems = append(problems, fmt.Sprintf("%s: unknown dialect %q", rc.ID, id))
			}
		}
		c.Constructs = append(c.Constructs, construct{
			ID: rc.ID, Area: rc.Area, Kind: rc.Kind, Node: rc.Node, Status: rc.Status, Dialects: ds,
		})
	}
	if len(problems) > 0 {
		return nil, fmt.Errorf("%s: %d problem(s):\n  - %s", path, len(problems), strings.Join(problems, "\n  - "))
	}
	return c, nil
}

type rawFunctionSnapshot struct {
	Dialect       string            `json:"dialect"`
	Source        string            `json:"source"`
	HarvestedAt   string            `json:"harvested_at"`
	ServerVersion string            `json:"server_version"`
	Functions     []json.RawMessage `json:"functions"`
}

type functionSummary struct {
	Dialect       string
	Harvested     bool
	Count         int
	Source        string
	HarvestedAt   string
	ServerVersion string
	File          string
}

func loadFunctions(root string, c *catalog) ([]functionSummary, error) {
	dir := filepath.Join(root, "catalog", "functions")
	entries, err := os.ReadDir(dir)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	found := make(map[string]functionSummary)
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		path := filepath.Join(dir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var snap rawFunctionSnapshot
		if err := json.Unmarshal(data, &snap); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if !c.dialectIDs[snap.Dialect] {
			return nil, fmt.Errorf("%s: unknown dialect %q", path, snap.Dialect)
		}
		if _, dup := found[snap.Dialect]; dup {
			return nil, fmt.Errorf("%s: duplicate function snapshot for dialect %q", path, snap.Dialect)
		}
		found[snap.Dialect] = functionSummary{
			Dialect:       snap.Dialect,
			Harvested:     true,
			Count:         len(snap.Functions),
			Source:        snap.Source,
			HarvestedAt:   snap.HarvestedAt,
			ServerVersion: snap.ServerVersion,
			File:          e.Name(),
		}
	}
	out := make([]functionSummary, 0, len(c.Dialects))
	for _, d := range c.Dialects {
		if s, ok := found[d.ID]; ok {
			out = append(out, s)
		} else {
			out = append(out, functionSummary{Dialect: d.ID})
		}
	}
	return out, nil
}

type areaStat struct {
	Area        string
	Total       int
	Implemented int
	Planned     int
	Percent     float64
}

type dialectStat struct {
	ID          string
	Name        string
	Total       int
	Implemented int
	Planned     int
	Percent     float64
}

type plannedItem struct {
	ID       string
	Area     string
	Node     string
	Kind     string
	Dialects string
}

type report struct {
	Total        int
	Implemented  int
	Planned      int
	Percent      float64
	DialectCount int
	Areas        []areaStat
	Dialects     []dialectStat
	PlannedItems []plannedItem
	Functions    []functionSummary
}

func pct(done, total int) float64 {
	if total == 0 {
		return 0
	}
	return float64(done) * 100 / float64(total)
}

func buildReport(c *catalog, fns []functionSummary) report {
	r := report{
		Total:        len(c.Constructs),
		DialectCount: len(c.Dialects),
		Functions:    fns,
	}

	areaCounts := make(map[string]*areaStat)
	areaRank := make(map[string]int, len(areaOrder))
	for i, a := range areaOrder {
		areaRank[a] = i
	}
	dialectIdx := make(map[string]int, len(c.Dialects))
	for i, d := range c.Dialects {
		dialectIdx[d.ID] = i
		r.Dialects = append(r.Dialects, dialectStat{ID: d.ID, Name: d.Name})
	}

	for _, ct := range c.Constructs {
		as := areaCounts[ct.Area]
		if as == nil {
			as = &areaStat{Area: ct.Area}
			areaCounts[ct.Area] = as
		}
		as.Total++
		if ct.Status == statusImplemented {
			r.Implemented++
			as.Implemented++
		} else {
			r.Planned++
			as.Planned++
		}
		for _, id := range ct.Dialects {
			i, ok := dialectIdx[id]
			if !ok {
				continue // validation already catches this; stay defensive
			}
			r.Dialects[i].Total++
			if ct.Status == statusImplemented {
				r.Dialects[i].Implemented++
			} else {
				r.Dialects[i].Planned++
			}
		}
		if ct.Status == statusPlanned {
			r.PlannedItems = append(r.PlannedItems, plannedItem{
				ID: ct.ID, Area: ct.Area, Node: ct.Node, Kind: ct.Kind, Dialects: strings.Join(ct.Dialects, ", "),
			})
		}
	}
	r.Percent = pct(r.Implemented, r.Total)

	areas := make([]string, 0, len(areaCounts))
	for a := range areaCounts {
		areas = append(areas, a)
	}
	sort.Slice(areas, func(i, j int) bool {
		ri, iok := areaRank[areas[i]]
		rj, jok := areaRank[areas[j]]
		switch {
		case iok && jok:
			return ri < rj
		case iok != jok:
			return iok
		default:
			return areas[i] < areas[j]
		}
	})
	for _, a := range areas {
		as := areaCounts[a]
		as.Percent = pct(as.Implemented, as.Total)
		r.Areas = append(r.Areas, *as)
	}

	for i := range r.Dialects {
		r.Dialects[i].Percent = pct(r.Dialects[i].Implemented, r.Dialects[i].Total)
	}
	sort.SliceStable(r.PlannedItems, func(i, j int) bool {
		ri, rj := areaRank[r.PlannedItems[i].Area], areaRank[r.PlannedItems[j].Area]
		if ri != rj {
			return ri < rj
		}
		return r.PlannedItems[i].ID < r.PlannedItems[j].ID
	})
	return r
}

func renderPage(r report) ([]byte, error) {
	var buf bytes.Buffer
	if err := pageTemplate.Execute(&buf, r); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func printSummary(w io.Writer, r report) {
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
}

func run(root string, check bool, out io.Writer) error {
	c, err := loadCatalog(root)
	if err != nil {
		return err
	}
	fns, err := loadFunctions(root, c)
	if err != nil {
		return err
	}
	rep := buildReport(c, fns)
	page, err := renderPage(rep)
	if err != nil {
		return err
	}
	target := filepath.Join(root, "docs", "catalog.html")
	if check {
		existing, err := os.ReadFile(target)
		if err != nil {
			return fmt.Errorf("read %s: %w (run: go run ./cmd/catalog)", target, err)
		}
		norm := bytes.ReplaceAll(existing, []byte("\r\n"), []byte("\n"))
		if !bytes.Equal(norm, page) {
			return fmt.Errorf("%s is out of date; run: go run ./cmd/catalog", target)
		}
		fmt.Fprintln(out, "catalog: docs/catalog.html is up to date")
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(target, page, 0o644); err != nil {
		return err
	}
	printSummary(out, rep)
	fmt.Fprintf(out, "wrote %s\n", target)
	return nil
}

func main() {
	root := flag.String("root", ".", "repository root (contains catalog/ and docs/)")
	check := flag.Bool("check", false, "fail if docs/catalog.html is out of date (do not write)")
	flag.Parse()
	if err := run(*root, *check, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "catalog:", err)
		os.Exit(1)
	}
}

var pageTemplate = template.Must(template.New("catalog").Parse(`<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>squill — catalog &amp; progress</title>
<style>
  :root {
    --bg: #0d1117; --panel: #161b22; --border: #30363d;
    --fg: #e6edf3; --muted: #8b949e; --accent: #7ee787; --accent2: #79c0ff; --warn: #ffa657;
  }
  * { box-sizing: border-box; }
  body { margin: 0; background: var(--bg); color: var(--fg); font: 16px/1.6 ui-sans-serif, system-ui, -apple-system, "Segoe UI", Roboto, sans-serif; }
  a { color: var(--accent2); text-decoration: none; }
  a:hover { text-decoration: underline; }
  code { font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace; font-size: 13px; color: var(--fg); }
  .wrap { max-width: 1040px; margin: 0 auto; padding: 0 24px; }
  header { padding: 56px 0 28px; border-bottom: 1px solid var(--border); }
  .brand { display: flex; align-items: center; gap: 12px; font-weight: 700; letter-spacing: .04em; text-transform: uppercase; color: var(--muted); font-size: 13px; }
  .dot { width: 10px; height: 10px; border-radius: 50%; background: var(--accent); display: inline-block; }
  h1 { font-size: clamp(32px, 6vw, 52px); line-height: 1.05; margin: 16px 0 12px; letter-spacing: -0.03em; }
  h1 span { color: var(--accent); }
  .tag { color: var(--muted); max-width: 760px; margin: 0; }
  section { padding: 36px 0; border-bottom: 1px solid var(--border); }
  h2 { font-size: 22px; margin: 0 0 14px; }
  p { color: var(--muted); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(190px, 1fr)); gap: 14px; margin-top: 14px; }
  .card { background: var(--panel); border: 1px solid var(--border); border-radius: 10px; padding: 16px 18px; }
  .card h3 { margin: 0 0 4px; font-size: 13px; color: var(--muted); font-weight: 600; text-transform: uppercase; letter-spacing: .04em; }
  .card .big { font-size: 28px; font-weight: 700; color: var(--fg); }
  .card .sub { font-size: 13px; color: var(--muted); }
  .table-wrap { overflow-x: auto; border: 1px solid var(--border); border-radius: 10px; background: var(--panel); }
  table { border-collapse: collapse; width: 100%; font-size: 14px; }
  th, td { padding: 9px 12px; border-bottom: 1px solid var(--border); text-align: left; vertical-align: top; }
  th { background: #1c2129; font-weight: 600; }
  td { color: var(--muted); }
  tr:last-child td { border-bottom: 0; }
  td.id, td.num { color: var(--fg); font-variant-numeric: tabular-nums; white-space: nowrap; }
  progress { accent-color: var(--accent); width: 110px; height: 12px; vertical-align: middle; }
  .pill { display: inline-block; padding: 1px 8px; border-radius: 999px; border: 1px solid var(--border); font-size: 12px; color: var(--muted); }
  .ok { color: var(--accent); }
  .todo { color: var(--warn); }
  footer { padding: 28px 0 56px; color: var(--muted); font-size: 14px; }
  .back { font-size: 14px; }
</style>
</head>
<body>
<header>
  <div class="wrap">
    <div class="brand"><span class="dot"></span> squill &nbsp;·&nbsp; catalog &amp; progress</div>
    <h1>What's <span>in</span>, what's <span>next</span>.</h1>
    <p class="tag">Progress dashboard generated from <code>catalog/constructs.json</code> + harvested function inventories in <code>catalog/functions/</code>. Implementation status lives here; dialect behavior (native / emulated / unsupported) lives in <code>features.go</code>.</p>
    <p class="back"><a href="index.html">&larr; back to squill</a> &nbsp;·&nbsp; <a href="https://github.com/denisaditya0/squill/blob/main/docs/reference.md">surface reference</a></p>
  </div>
</header>

<section>
  <div class="wrap">
    <h2>Construct coverage</h2>
    <div class="grid">
      <div class="card"><h3>Constructs</h3><div class="big">{{.Implemented}} / {{.Total}}</div><div class="sub">{{printf "%.1f" .Percent}}% implemented</div></div>
      <div class="card"><h3>Planned</h3><div class="big">{{.Planned}}</div><div class="sub">constructs still open</div></div>
      <div class="card"><h3>Dialects</h3><div class="big">{{.DialectCount}}</div><div class="sub">tracked dialect variants</div></div>
      <div class="card"><h3>Function snapshots</h3><div class="big">{{len .Functions}}</div><div class="sub">per-dialect inventories below</div></div>
    </div>
    <p style="margin-top:14px">Each construct is counted once overall; the per-dialect rows only count constructs applicable to that dialect (for example <code>RETURNING</code> is tracked for PostgreSQL and SQLite only).</p>
    <div class="table-wrap" style="margin-top:12px">
      <table>
        <thead><tr><th>Dialect</th><th>Implemented</th><th>Total</th><th>Planned</th><th>Progress</th></tr></thead>
        <tbody>
        {{range .Dialects}}
          <tr>
            <td class="id">{{.Name}}</td>
            <td class="num">{{.Implemented}}</td>
            <td class="num">{{.Total}}</td>
            <td class="num">{{.Planned}}</td>
            <td class="num"><progress value="{{.Implemented}}" max="{{if .Total}}{{.Total}}{{else}}1{{end}}"></progress> {{printf "%.1f" .Percent}}%</td>
          </tr>
        {{end}}
        </tbody>
      </table>
    </div>
    <div class="table-wrap" style="margin-top:16px">
      <table>
        <thead><tr><th>Area</th><th>Implemented</th><th>Total</th><th>Planned</th><th>Progress</th></tr></thead>
        <tbody>
        {{range .Areas}}
          <tr>
            <td class="id">{{.Area}}</td>
            <td class="num">{{.Implemented}}</td>
            <td class="num">{{.Total}}</td>
            <td class="num">{{.Planned}}</td>
            <td class="num"><progress value="{{.Implemented}}" max="{{.Total}}"></progress> {{printf "%.1f" .Percent}}%</td>
          </tr>
        {{end}}
        </tbody>
      </table>
    </div>
  </div>
</section>

<section>
  <div class="wrap">
    <h2>Function inventories (harvested)</h2>
    <p>Raw function/operator lists dumped from each engine (see <code>catalog/SOURCES.md</code> for the harvest queries and commands). Generic <code>Func[T]</code> makes every valid function reachable; curated typed wrappers are tracked separately as constructs.</p>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Dialect</th><th>Status</th><th>Functions</th><th>Source</th><th>Server version</th><th>Harvested</th></tr></thead>
        <tbody>
        {{range .Functions}}
          <tr>
            <td class="id">{{.Dialect}}</td>
            {{if .Harvested}}
            <td class="ok">harvested</td>
            <td class="num">{{.Count}}</td>
            <td>{{.Source}}</td>
            <td>{{.ServerVersion}}</td>
            <td>{{.HarvestedAt}}</td>
            {{else}}
            <td class="todo">not harvested</td>
            <td class="num">&mdash;</td>
            <td>&mdash;</td>
            <td>&mdash;</td>
            <td>&mdash;</td>
            {{end}}
          </tr>
        {{end}}
        </tbody>
      </table>
    </div>
  </div>
</section>

<section>
  <div class="wrap">
    <h2>Planned backlog ({{len .PlannedItems}})</h2>
    <div class="table-wrap">
      <table>
        <thead><tr><th>Area</th><th>ID</th><th>Node / concept</th><th>Dialects</th></tr></thead>
        <tbody>
        {{range .PlannedItems}}
          <tr>
            <td class="id">{{.Area}}</td>
            <td><code>{{.ID}}</code></td>
            <td>{{.Node}}</td>
            <td>{{.Dialects}}</td>
          </tr>
        {{end}}
        </tbody>
      </table>
    </div>
  </div>
</section>

<footer>
  <div class="wrap">
    Generated from <code>catalog/constructs.json</code> by <code>go run ./cmd/catalog</code> &mdash; do not edit this file by hand. CI runs <code>go run ./cmd/catalog -check</code>.
  </div>
</footer>
</body>
</html>
`))
