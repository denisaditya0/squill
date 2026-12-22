// Package sqlcorpus builds an internal reference corpus out of the regression
// suites the database engines ship themselves.
//
// The corpus is a build artifact, never a source file: .gitignore keeps the
// output out of the repository and each engine's licence stays with the engine.
// Three things consume it:
//
//   - one real, engine-tested statement per catalog construct, so a node gets
//     implemented against a reference instead of a guess (reference.md);
//   - a frequency-ranked backlog of the planned constructs the engines
//     themselves exercise most (gap-report.md);
//   - parser input for the SQL-first import, which has to re-render these
//     statements per dialect before it may claim support.
//
// Nothing here renders SQL with squill: the statements are harvested, normalized
// and classified. Turning any of them into builder calls is the reviewer's job.
package sqlcorpus

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/denisaditya0/squill/internal/catalog"
)

// Config controls one corpus build.
type Config struct {
	// Root is the repository root (holds catalog/constructs.json). Optional
	// unless a report is requested.
	Root string
	// SrcRoot is a local checkout of the engines. When empty, files are fetched
	// over HTTP and cached under CacheDir.
	SrcRoot string
	// OutDir is where the corpus and the reports are written.
	OutDir string
	// CacheDir holds downloaded upstream files so repeat builds work offline.
	// Defaults to OutDir/.cache.
	CacheDir string
	// BaseURLs overrides a suite's download base URL, keyed by Suite.
	BaseURLs map[string]string
	// Client is the HTTP client used for downloads.
	Client *http.Client
	// Log receives progress and warnings. Nil discards them.
	Log func(format string, args ...any)
	// Dialects filters the sources. Empty keeps every source.
	Dialects []string
	// MaxStatements caps the statements kept per upstream file (0 = no cap).
	MaxStatements int
	// Strict turns a missing upstream file into an error.
	Strict bool
	// Report writes gap-report.md.
	Report bool
	// Reference writes reference.md.
	Reference bool
}

// Stats summarizes a build.
type Stats struct {
	Files      int
	Statements int
	Duplicates int
	Skipped    int
	ByDialect  map[string]*DialectStats
}

// DialectStats is the per-dialect slice of Stats.
type DialectStats struct {
	Files      int
	Statements int
	Duplicates int
}

func (s *Stats) dialect(id string) *DialectStats {
	d := s.ByDialect[id]
	if d == nil {
		d = &DialectStats{}
		s.ByDialect[id] = d
	}
	return d
}

const manifestVersion = 1

// Manifest is the machine-readable index of one corpus build.
type Manifest struct {
	Version int            `json:"version"`
	Note    string         `json:"note"`
	Files   []FileEntry    `json:"files"`
	Totals  ManifestTotals `json:"totals"`
}

// FileEntry is one harvested upstream file.
type FileEntry struct {
	Dialect    string `json:"dialect"`
	Suite      string `json:"suite"`
	License    string `json:"license"`
	Source     string `json:"source"`
	Corpus     string `json:"corpus"`
	SHA256     string `json:"sha256"`
	Bytes      int    `json:"bytes"`
	Statements int    `json:"statements"`
	Duplicates int    `json:"duplicates"`
}

// ManifestTotals are the manifest-wide counters.
type ManifestTotals struct {
	Files      int            `json:"files"`
	Statements int            `json:"statements"`
	Duplicates int            `json:"duplicates"`
	ByDialect  map[string]int `json:"by_dialect"`
}

// Run harvests every selected source into cfg.OutDir and builds the reports
// requested by cfg.
func Run(cfg Config) (*Stats, error) {
	if strings.TrimSpace(cfg.OutDir) == "" {
		return nil, errors.New("sqlcorpus: OutDir is required")
	}
	if cfg.Root == "" {
		cfg.Root = "."
	}
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 60 * time.Second}
	}
	if cfg.CacheDir == "" {
		cfg.CacheDir = filepath.Join(cfg.OutDir, ".cache")
	}
	if cfg.MaxStatements < 0 {
		cfg.MaxStatements = 0
	}
	sources, err := selected(cfg.Dialects)
	if err != nil {
		return nil, err
	}

	stats := &Stats{ByDialect: map[string]*DialectStats{}}
	manifest := Manifest{
		Version: manifestVersion,
		Note:    "generated locally by cmd/sqlcorpus; never commit this directory",
	}
	findings := newFindings()
	seen := map[string]map[string]bool{}

	for _, src := range sources {
		ds := stats.dialect(src.Dialect)
		for _, name := range src.Files {
			data, from, err := load(cfg, src, name)
			if err != nil {
				if !cfg.Strict && errors.Is(err, errNotFound) {
					cfg.Log("skip %s/%s: not upstream", src.Suite, name)
					stats.Skipped++
					continue
				}
				return nil, err
			}
			kept, dropped := dedupe(src.Dialect, extractStatements(string(data), src), seen, cfg.MaxStatements)

			for _, stmt := range kept {
				findings.add(src.Dialect, stmt, detect(stmt))
			}

			rel := filepath.Join(src.Dialect, corpusName(src.Suite, name))
			if err := writeCorpusFile(filepath.Join(cfg.OutDir, rel), src, from, data, kept, dropped); err != nil {
				return nil, err
			}

			entry := FileEntry{
				Dialect:    src.Dialect,
				Suite:      src.Suite,
				License:    src.License,
				Source:     from,
				Corpus:     filepath.ToSlash(rel),
				SHA256:     digest(data),
				Bytes:      len(data),
				Statements: len(kept),
				Duplicates: dropped,
			}
			manifest.Files = append(manifest.Files, entry)

			stats.Files++
			stats.Statements += len(kept)
			stats.Duplicates += dropped
			ds.Files++
			ds.Statements += len(kept)
			ds.Duplicates += dropped

			cfg.Log("%s/%s: %d statements (%d duplicate/dropped, %d bytes)", src.Suite, name, len(kept), dropped, len(data))
		}
	}

	manifest.Totals = ManifestTotals{
		Files:      stats.Files,
		Statements: stats.Statements,
		Duplicates: stats.Duplicates,
		ByDialect:  map[string]int{},
	}
	for id, d := range stats.ByDialect {
		manifest.Totals.ByDialect[id] = d.Statements
	}
	if err := writeJSON(filepath.Join(cfg.OutDir, "manifest.json"), manifest); err != nil {
		return nil, err
	}

	if !cfg.Report && !cfg.Reference {
		return stats, nil
	}
	cat, err := catalog.Load(cfg.Root)
	if err != nil {
		return nil, fmt.Errorf("sqlcorpus: load catalog (needed by the reports): %w", err)
	}
	if cfg.Report {
		if err := writeText(filepath.Join(cfg.OutDir, "gap-report.md"), gapReport(stats, findings, cat)); err != nil {
			return nil, err
		}
	}
	if cfg.Reference {
		if err := writeText(filepath.Join(cfg.OutDir, "reference.md"), reference(fmt.Sprintf("%d", stats.Statements), findings, cat)); err != nil {
			return nil, err
		}
	}
	return stats, nil
}

var errNotFound = errors.New("not found upstream")

// load returns the raw upstream file plus a provenance string. A local checkout
// always wins, so a build can be pinned to an exact clone; otherwise the file is
// served from the cache and downloaded on a miss.
func load(cfg Config, src Source, name string) ([]byte, string, error) {
	if cfg.SrcRoot != "" {
		path := filepath.Join(cfg.SrcRoot, filepath.FromSlash(src.Dir), name)
		data, err := os.ReadFile(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil, "", fmt.Errorf("%s: %w", path, errNotFound)
			}
			return nil, "", fmt.Errorf("sqlcorpus: read %s: %w", path, err)
		}
		return data, path, nil
	}

	url := src.BaseURL + name
	if base, ok := cfg.BaseURLs[src.Suite]; ok {
		url = strings.TrimSuffix(base, "/") + "/" + name
	}
	cached := filepath.Join(cfg.CacheDir, src.Suite, name)
	if _, err := os.Stat(cached + ".missing"); err == nil {
		return nil, "", fmt.Errorf("%s: %w", url, errNotFound)
	}
	if data, err := os.ReadFile(cached); err == nil {
		return data, url, nil
	}

	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("sqlcorpus: request %s: %w", url, err)
	}
	resp, err := cfg.Client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("sqlcorpus: fetch %s: %w", url, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusNotFound {
		// Remember the miss so an offline rebuild degrades the same way instead
		// of trying the network for every file that was never there.
		if err := os.MkdirAll(filepath.Dir(cached), 0o755); err == nil {
			_ = os.WriteFile(cached+".missing", nil, 0o644)
		}
		return nil, "", fmt.Errorf("%s: %w", url, errNotFound)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, "", fmt.Errorf("sqlcorpus: fetch %s: status %s", url, resp.Status)
	}
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, "", fmt.Errorf("sqlcorpus: read %s: %w", url, err)
	}
	if err := os.MkdirAll(filepath.Dir(cached), 0o755); err != nil {
		cfg.Log("cache %s: %v", cached, err)
	} else if err := os.WriteFile(cached, data, 0o644); err != nil {
		cfg.Log("cache %s: %v", cached, err)
	}
	return data, url, nil
}

// dedupe keeps the first statement of each shape per dialect and reports how
// many were dropped (duplicates of an earlier statement, or above MaxStatements).
func dedupe(dialectID string, stmts []string, seen map[string]map[string]bool, max int) (kept []string, dropped int) {
	set := seen[dialectID]
	if set == nil {
		set = make(map[string]bool, len(stmts))
		seen[dialectID] = set
	}
	kept = make([]string, 0, len(stmts))
	for _, stmt := range stmts {
		key := shape(stmt)
		if set[key] {
			dropped++
			continue
		}
		if max > 0 && len(kept) >= max {
			dropped++
			continue
		}
		set[key] = true
		kept = append(kept, stmt)
	}
	return kept, dropped
}

// corpusName turns an upstream file name into the corpus file name.
func corpusName(suite, name string) string {
	base := strings.TrimSuffix(name, filepath.Ext(name))
	base = strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		}
		return '_'
	}, base)
	return suite + "__" + base + ".sql"
}

func writeCorpusFile(path string, src Source, provenance string, raw []byte, stmts []string, dropped int) error {
	var b strings.Builder
	b.Grow(len(raw))
	fmt.Fprintf(&b, "-- squill reference corpus (generated by cmd/sqlcorpus; do not commit)\n")
	fmt.Fprintf(&b, "-- dialect: %s\n", src.Dialect)
	fmt.Fprintf(&b, "-- suite: %s (ref %s)\n", src.Suite, src.Ref)
	fmt.Fprintf(&b, "-- source: %s\n", provenance)
	fmt.Fprintf(&b, "-- license: %s\n", src.License)
	fmt.Fprintf(&b, "-- sha256: %s\n", digest(raw))
	fmt.Fprintf(&b, "-- statements: %d kept, %d duplicate/dropped\n\n", len(stmts), dropped)
	for _, stmt := range stmts {
		b.WriteString(stmt)
		b.WriteString(";\n\n")
	}
	return writeText(path, b.String())
}

func writeText(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("sqlcorpus: create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return fmt.Errorf("sqlcorpus: write %s: %w", path, err)
	}
	return nil
}

func writeJSON(path string, v any) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return fmt.Errorf("sqlcorpus: encode %s: %w", path, err)
	}
	return writeText(path, string(data)+"\n")
}

func digest(data []byte) string {
	return fmt.Sprintf("%x", sha256.Sum256(data))
}

var (
	shapeDollarRe = regexp.MustCompile(`\$[A-Za-z_]*\$[\s\S]*?\$[A-Za-z_]*\$`)
	shapeStringRe = regexp.MustCompile(`'(?:[^']|'')*'`)
	shapeNumberRe = regexp.MustCompile(`\b\d+(?:\.\d+)?\b`)
)

// shape blanks out the parts of a statement that vary between test cases, so two
// statements that only differ in literals collapse to one corpus entry.
func shape(stmt string) string {
	// ReplaceAllLiteralString: "$" is metacharacter syntax in the replacement
	// template, and the placeholder itself is dollar-quoted.
	stmt = shapeDollarRe.ReplaceAllLiteralString(stmt, "$$?$$")
	stmt = shapeStringRe.ReplaceAllString(stmt, "'?'")
	return shapeNumberRe.ReplaceAllString(stmt, "?")
}
