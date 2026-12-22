package squill_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The statement corpus itself is local-only (testdata/sql/corpus/ is ignored):
// it holds application SQL and engine examples, which do not belong in the
// repository. docs/sql-corpus.md keeps the construct list and the verdict for
// each row; these tests check that the two agree whenever the local set exists,
// and skip in CI where it does not.

var (
	corpusTagRe = regexp.MustCompile(`\b([A-Z][0-9]+)\b`)
	docRowRe    = regexp.MustCompile(`(?m)^\| ([A-Z][0-9]+) \|`)
)

// corpusFiles returns the local corpus files, skipping the test when the
// directory is absent or empty (CI never has it).
func corpusFiles(t *testing.T) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join("testdata", "sql", "corpus", "*.sql"))
	if err != nil {
		t.Fatalf("glob: %v", err)
	}
	if len(files) == 0 {
		t.Skip("no local statement corpus (testdata/sql/corpus/ is local-only)")
	}
	return files
}

// corpusStatuses is the vocabulary docs/sql-corpus.md may use. "typed" is a
// claim, not a guess: a typed row must name the node that renders it.
var corpusStatuses = map[string]bool{
	"typed":    true,
	"weird":    true, // typed, but the call site reads oddly (recorded, not hidden)
	"fragment": true, // built, with one Raw leaf
	"raw":      true, // no node; the statement is RawSQL
}

// TestCorpusStatusVocabulary keeps the verdict column honest. Rows whose status
// cell is exactly one quoted word are checked against the vocabulary above;
// free-form cells (the "Was" column of the Open items table) are skipped.
func TestCorpusStatusVocabulary(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("docs", "sql-corpus.md"))
	if err != nil {
		t.Fatalf("read docs/sql-corpus.md: %v", err)
	}
	statusRe := regexp.MustCompile("^\\s*`([a-z-]+)`\\s*$")
	for _, line := range strings.Split(string(doc), "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := strings.Split(line, "|")
		if len(cells) < 4 {
			continue
		}
		m := statusRe.FindStringSubmatch(cells[3])
		if m == nil {
			continue // not a status cell (header, legend prose, Open items "Was")
		}
		if !corpusStatuses[m[1]] {
			t.Errorf("unknown corpus status %q in row: %s", m[1], strings.TrimSpace(line))
		}
	}
}

func TestCorpusTagsMatchDocs(t *testing.T) {
	files := corpusFiles(t)

	inFiles := map[string]string{} // tag -> file
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			if !strings.HasPrefix(strings.TrimSpace(line), "--") {
				continue
			}
			for _, m := range corpusTagRe.FindAllStringSubmatch(line, -1) {
				if prev, dup := inFiles[m[1]]; dup {
					t.Errorf("tag %s appears in both %s and %s", m[1], prev, filepath.Base(f))
				}
				inFiles[m[1]] = filepath.Base(f)
			}
		}
	}

	doc, err := os.ReadFile(filepath.Join("docs", "sql-corpus.md"))
	if err != nil {
		t.Fatalf("read docs/sql-corpus.md: %v", err)
	}
	inDocs := map[string]bool{}
	for _, m := range docRowRe.FindAllStringSubmatch(string(doc), -1) {
		inDocs[m[1]] = true
	}

	var missingDoc, missingFile []string
	for tag, file := range inFiles {
		if !inDocs[tag] {
			missingDoc = append(missingDoc, tag+" ("+file+")")
		}
	}
	for tag := range inDocs {
		if _, ok := inFiles[tag]; !ok {
			missingFile = append(missingFile, tag)
		}
	}
	sort.Strings(missingDoc)
	sort.Strings(missingFile)
	if len(missingDoc) > 0 {
		t.Errorf("tagged locally but not documented in docs/sql-corpus.md: %s", strings.Join(missingDoc, ", "))
	}
	if len(missingFile) > 0 {
		t.Errorf("documented in docs/sql-corpus.md but missing from the local corpus: %s", strings.Join(missingFile, ", "))
	}
}

// TestCorpusPlaceholderDialect catches the cheap mistake of pasting a
// PostgreSQL statement into the MySQL/SQLite file: those dialects never use $n.
func TestCorpusPlaceholderDialect(t *testing.T) {
	dollar := regexp.MustCompile(`\$[0-9]+`)
	for _, name := range []string{"mysql.sql", "sqlite.sql"} {
		path := filepath.Join("testdata", "sql", "corpus", name)
		if _, err := os.Stat(path); err != nil {
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if m := dollar.FindString(string(data)); m != "" {
			t.Errorf("%s uses a PostgreSQL placeholder %q; MySQL/SQLite use ?", name, m)
		}
	}
}

// TestCorpusBlocksAreTerminated checks the shape of each tagged block: the tag
// comment is followed by SQL that ends in ';' before the next tag, and files
// stay LF-only with a trailing newline.
func TestCorpusBlocksAreTerminated(t *testing.T) {
	tagLineRe := regexp.MustCompile(`^--\s*([A-Z][0-9]+)\b`)
	for _, f := range corpusFiles(t) {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if len(data) == 0 || data[len(data)-1] != '\n' {
			t.Errorf("%s does not end with a newline", f)
		}
		if strings.Contains(string(data), "\r\n") {
			t.Errorf("%s has CRLF line endings; the corpus is LF-only", f)
		}

		var tag, body strings.Builder
		flush := func() {
			if tag.Len() == 0 {
				return
			}
			if !strings.Contains(body.String(), ";") {
				t.Errorf("%s: block %s has no ';'-terminated statement", filepath.Base(f), tag.String())
			}
		}
		for _, line := range strings.Split(string(data), "\n") {
			if m := tagLineRe.FindStringSubmatch(line); m != nil {
				flush()
				tag.Reset()
				tag.WriteString(m[1])
				body.Reset()
				continue
			}
			body.WriteString(line)
			body.WriteByte('\n')
		}
		flush()
	}
}
