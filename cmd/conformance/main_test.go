package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/denisaditya0/squill/internal/conformance"
)

func TestRunWritesScriptsAndMarkers(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "out")
	if err := run(dir); err != nil {
		t.Fatalf("run: %v", err)
	}
	want := len(conformance.Cases())
	for _, name := range []string{"postgresql", "mysql", "sqlite"} {
		script, err := os.ReadFile(filepath.Join(dir, name+".sql"))
		if err != nil {
			t.Fatalf("%s script: %v", name, err)
		}
		if !strings.Contains(string(script), "ok:like_escape") {
			t.Errorf("%s script has no cases", name)
		}
		markers, err := os.ReadFile(filepath.Join(dir, "expected", name+".expected"))
		if err != nil {
			t.Fatalf("%s markers: %v", name, err)
		}
		if got := strings.Count(string(markers), "ok:"); got != want {
			t.Errorf("%s markers = %d, want %d", name, got, want)
		}
	}
	if countLines("a\nb\n") != 2 || countLines("") != 0 {
		t.Error("countLines is wrong")
	}
}
