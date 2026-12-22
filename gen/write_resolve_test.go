package gen

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestValidateDSNForms(t *testing.T) {
	for _, ok := range []string{"env:PG_DSN", "file:/tmp/dsn.txt"} {
		if err := ValidateDSN(ok); err != nil {
			t.Errorf("ValidateDSN(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{
		"",
		"env:",
		"file:",
		"postgres://user:pass@localhost/db",
		"postgresql://localhost/db",
	} {
		if err := ValidateDSN(bad); err == nil {
			t.Errorf("ValidateDSN(%q) accepted a literal or empty DSN", bad)
		}
	}
}

func TestResolveDSNErrors(t *testing.T) {
	t.Setenv("SQUILL_EMPTY_DSN", "")
	if _, err := resolveDSN("env:SQUILL_EMPTY_DSN"); err == nil || !strings.Contains(err.Error(), "empty or unset") {
		t.Errorf("empty env DSN err = %v", err)
	}
	if _, err := resolveDSN("env:SQUILL_UNSET_DSN_FOR_TESTS"); err == nil || !strings.Contains(err.Error(), "empty or unset") {
		t.Errorf("unset env DSN err = %v", err)
	}
	if _, err := resolveDSN("file:" + filepath.Join(t.TempDir(), "missing.txt")); err == nil || !strings.Contains(err.Error(), "reading DSN file") {
		t.Errorf("missing DSN file err = %v", err)
	}

	blank := filepath.Join(t.TempDir(), "blank.txt")
	if err := os.WriteFile(blank, []byte("\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDSN("file:" + blank); err == nil || !strings.Contains(err.Error(), "is empty") {
		t.Errorf("blank DSN file err = %v", err)
	}

	// A file at the size cap is rejected rather than silently truncated.
	big := filepath.Join(t.TempDir(), "big.txt")
	if err := os.WriteFile(big, []byte(strings.Repeat("x", maxDSNFile)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveDSN("file:" + big); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Errorf("oversized DSN file err = %v", err)
	}

	// CRLF and a trailing newline are fine.
	crlf := filepath.Join(t.TempDir(), "crlf.txt")
	if err := os.WriteFile(crlf, []byte("postgres://a\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := resolveDSN("file:" + crlf); err != nil || got != "postgres://a" {
		t.Errorf("resolveDSN(CRLF file) = %q, %v", got, err)
	}
}

func TestWriteFilesRejectsBadTargets(t *testing.T) {
	files := map[string][]byte{"schema.go": []byte(GeneratedHeader + "\n\npackage p\n")}
	if err := WriteFiles("", files); err == nil || !strings.Contains(err.Error(), "missing output directory") {
		t.Errorf("empty out err = %v", err)
	}
	for _, name := range []string{".", "..", "sub/schema.go"} {
		if err := WriteFiles(t.TempDir(), map[string][]byte{name: files["schema.go"]}); err == nil ||
			!strings.Contains(err.Error(), "invalid generated file name") {
			t.Errorf("name %q err = %v", name, err)
		}
	}
}

// TestWriteFilesKeepsHandWrittenRows makes sure the stale-file cleanup only
// removes a rows.go that this tool generated.
func TestWriteFilesKeepsHandWrittenRows(t *testing.T) {
	dir := t.TempDir()
	schema := map[string][]byte{"schema.go": []byte(GeneratedHeader + "\n\npackage p\n")}
	if err := WriteFiles(dir, map[string][]byte{
		"schema.go": schema["schema.go"],
		"rows.go":   []byte(GeneratedHeader + "\n\npackage p\n"),
	}); err != nil {
		t.Fatal(err)
	}
	hand := filepath.Join(dir, "rows.go")
	if err := os.WriteFile(hand, []byte("package p\n\n// hand written\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Writing without rows.go must leave the hand-written file alone, and it
	// must not fail the whole write either.
	if err := WriteFiles(dir, schema); err != nil {
		t.Fatalf("WriteFiles: %v", err)
	}
	got, err := os.ReadFile(hand)
	if err != nil {
		t.Fatalf("hand-written rows.go was removed: %v", err)
	}
	if !strings.Contains(string(got), "hand written") {
		t.Errorf("rows.go was overwritten: %q", got)
	}
}

// TestWriteFilesTargetIsDirectory covers a target path that exists but cannot
// be read as a generated file (a directory), which must be refused.
func TestWriteFilesTargetIsDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "schema.go"), 0o755); err != nil {
		t.Fatal(err)
	}
	err := WriteFiles(dir, map[string][]byte{"schema.go": []byte(GeneratedHeader + "\n\npackage p\n")})
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("directory target err = %v", err)
	}
}
