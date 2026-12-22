package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// repoRoot is the module root relative to this package.
const repoRoot = "../.."

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// fixtureRoot copies the real constructs catalog into a temp root so tests can
// add (or omit) the optional snapshot directories.
func fixtureRoot(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, "catalog", "constructs.json"))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "catalog", "constructs.json"), string(data))
	return root
}

func TestRunReportsUnharvestedAndUndefined(t *testing.T) {
	var out bytes.Buffer
	if err := run(fixtureRoot(t), &out); err != nil {
		t.Fatalf("run: %v", err)
	}
	s := out.String()
	if !strings.Contains(s, "not harvested") {
		t.Errorf("output should report missing function snapshots:\n%s", s)
	}
	if !strings.Contains(s, "not defined") {
		t.Errorf("output should report missing codegen maps:\n%s", s)
	}
}

func TestRunSnapshotErrors(t *testing.T) {
	cases := []struct {
		name string
		path string
		body string
	}{
		{"functions", filepath.Join("catalog", "functions", "broken.json"), "{"},
		{"types", filepath.Join("catalog", "types", "broken.json"), "{"},
		{"codegen", filepath.Join("catalog", "codegen", "broken.json"), "{"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := fixtureRoot(t)
			writeFile(t, filepath.Join(root, tc.path), tc.body)
			var out bytes.Buffer
			if err := run(root, &out); err == nil {
				t.Fatalf("run accepted a malformed %s snapshot", tc.name)
			}
		})
	}
}

func TestExecute(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		root     string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{name: "default root", wantCode: 0, wantOut: "constructs:"},
		{name: "explicit root", args: []string{"-root", repoRoot}, wantCode: 0, wantOut: "constructs:"},
		{name: "missing catalog", args: []string{"-root", "tikimissing"}, wantCode: 1, wantErr: "catalog:"},
		{name: "bad flag", args: []string{"-nope"}, wantCode: 2, wantErr: "flag provided but not defined"},
		{name: "help", args: []string{"-h"}, wantCode: 0, wantErr: "Usage"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			args := tc.args
			if args == nil {
				args = []string{"-root", repoRoot}
			}
			if got := execute(args, &out, &errOut); got != tc.wantCode {
				t.Fatalf("execute(%v) = %d, want %d (stderr: %s)", args, got, tc.wantCode, errOut.String())
			}
			if tc.wantOut != "" && !strings.Contains(out.String(), tc.wantOut) {
				t.Errorf("stdout missing %q:\n%s", tc.wantOut, out.String())
			}
			if tc.wantErr != "" && !strings.Contains(errOut.String(), tc.wantErr) {
				t.Errorf("stderr missing %q:\n%s", tc.wantErr, errOut.String())
			}
		})
	}
}
