package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunRepo(t *testing.T) {
	var out bytes.Buffer
	if err := run(filepath.Join("..", ".."), &out); err != nil {
		t.Fatalf("run(repo): %v", err)
	}
	s := out.String()
	for _, want := range []string{"constructs:", "implemented", "postgresql", "oracle11", "functions"} {
		if !strings.Contains(s, want) {
			t.Errorf("summary missing %q:\n%s", want, s)
		}
	}
}

func TestRunInvalidRoot(t *testing.T) {
	var out bytes.Buffer
	if err := run(t.TempDir(), &out); err == nil {
		t.Fatal("expected error for missing catalog/constructs.json")
	}
}
