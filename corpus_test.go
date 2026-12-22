package squill_test

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The corpus is both a review artefact and, later, parser input for 0.6.0's
// SQL-first import. These tests keep the two halves in step: every tagged
// statement in testdata/sql/corpus/*.sql has a row in docs/sql-corpus.md and
// vice versa, and each file uses its dialect's placeholder syntax.

var (
	corpusTagRe = regexp.MustCompile(`\b([A-Z][0-9]+)\b`)
	docRowRe    = regexp.MustCompile(`(?m)^\| ([A-Z][0-9]+) \|`)
)

func TestCorpusTagsMatchDocs(t *testing.T) {
	files, err := filepath.Glob(filepath.Join("testdata", "sql", "corpus", "*.sql"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no corpus files: %v", err)
	}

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
		t.Errorf("tagged in a corpus file but not documented in docs/sql-corpus.md: %s", strings.Join(missingDoc, ", "))
	}
	if len(missingFile) > 0 {
		t.Errorf("documented in docs/sql-corpus.md but missing from testdata/sql/corpus/: %s", strings.Join(missingFile, ", "))
	}
}

// TestCorpusPlaceholderDialect catches the cheap mistake of pasting a
// PostgreSQL statement into the MySQL/SQLite file: those dialects never use $n.
func TestCorpusPlaceholderDialect(t *testing.T) {
	dollar := regexp.MustCompile(`\$[0-9]+`)
	for _, name := range []string{"mysql.sql", "sqlite.sql"} {
		data, err := os.ReadFile(filepath.Join("testdata", "sql", "corpus", name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if m := dollar.FindString(string(data)); m != "" {
			t.Errorf("%s uses a PostgreSQL placeholder %q; MySQL/SQLite use ?", name, m)
		}
	}
}

// TestCorpusFilesEndWithNewline keeps diffs clean when the corpus is extended.
func TestCorpusFilesEndWithNewline(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "sql", "corpus", "*.sql"))
	for _, f := range files {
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
	}
}

// TestCorpusBlocksAreTerminated checks the shape of each tagged block: the tag
// comment is followed by SQL that ends in ';' before the next tag. A block that
// runs into the next one (or has no statement at all) parses ambiguously and a
// 0.6.0 importer would have to guess.
func TestCorpusBlocksAreTerminated(t *testing.T) {
	files, _ := filepath.Glob(filepath.Join("testdata", "sql", "corpus", "*.sql"))
	tagLineRe := regexp.MustCompile(`^--\s*([A-Z][0-9]+)\b`)
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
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
