package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestGeneratedCodeCompiles builds and runs the generated package against the
// real squill API in a throwaway module: signature drift, an invalid type
// argument, or a `db` tag that no longer matches its column all fail here
// instead of in a user's tree. Needs the Go toolchain, no network (the module
// has no third-party requirements), and is skipped with -short.
func TestGeneratedCodeCompiles(t *testing.T) {
	if testing.Short() {
		t.Skip("compile check skipped in -short mode")
	}
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not available")
	}
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	s, cfg := baseConfig(t)
	cfg.Rows = true
	files, _, err := Generate(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("files = %v, want schema.go and rows.go", keys(files))
	}

	dir := t.TempDir()
	gomod := "module gencheck\n\ngo 1.27\n\nrequire github.com/denisaditya0/squill v0.0.0\n\nreplace github.com/denisaditya0/squill => " + filepath.ToSlash(repo) + "\n"
	if filepath.Separator == '\\' {
		gomod = "module gencheck\n\ngo 1.27\n\nrequire github.com/denisaditya0/squill v0.0.0\n\nreplace github.com/denisaditya0/squill => " + repo + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(dir, "dbschema")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(pkgDir, name), content, 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The temp program reads the generated structs back through reflection, so
	// the db tag and field-name mapping exec.StructScan relies on is exercised
	// at runtime, not just by textual assertions.
	const mainSrc = `package main

import (
	"fmt"
	"reflect"
	"sort"

	"gencheck/dbschema"
)

func main() {
	for _, v := range []any{dbschema.DocumentsRow{}, dbschema.UserEventsRow{}, dbschema.UsersRow{}} {
		t := reflect.TypeOf(v)
		tags := make([]string, 0, t.NumField())
		for i := 0; i < t.NumField(); i++ {
			f := t.Field(i)
			tags = append(tags, f.Tag.Get("db")+"="+f.Name)
		}
		sort.Strings(tags)
		fmt.Println(t.Name(), tags)
	}
}
`
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte(mainSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) ([]byte, error) {
		cmd := exec.Command(goBin, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
		return cmd.CombinedOutput()
	}
	if out, err := run("build", "./..."); err != nil {
		t.Fatalf("generated code does not compile: %v\n%s", err, out)
	}
	out, err := run("run", ".")
	if err != nil {
		t.Fatalf("generated code failed to run: %v\n%s", err, out)
	}
	for _, want := range []string{
		"DocumentsRow [id=ID path=Path tags=Tags]",
		"UserEventsRow [id=ID payload=Payload user_id=UserID]",
		"UsersRow [created_at=CreatedAt display_name=DisplayName email=Email id=ID meta=Meta score=Score]",
	} {
		if !strings.Contains(string(out), want) {
			t.Errorf("generated structs missing %q in:\n%s", want, out)
		}
	}
}
