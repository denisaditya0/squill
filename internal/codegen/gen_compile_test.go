package codegen

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestGeneratedCodeCompiles builds the generated package against the real
// squill API in a throwaway module, so a signature drift or an invalid type
// argument fails here instead of in a user's tree. It needs the Go toolchain
// and no network (the module has no third-party requirements), and is skipped
// with -short.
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
	files, _, err := Generate(s, cfg)
	if err != nil {
		t.Fatal(err)
	}
	src, ok := files["schema.go"]
	if !ok {
		t.Fatalf("files = %v", keys(files))
	}

	dir := t.TempDir()
	gomod := "module gencheck\n\ngo 1.27\n\nrequire github.com/denisaditya0/squill v0.0.0\n\nreplace github.com/denisaditya0/squill => " + filepath.ToSlash(repo) + "\n"
	if runtime.GOOS == "windows" {
		gomod = "module gencheck\n\ngo 1.27\n\nrequire github.com/denisaditya0/squill v0.0.0\n\nreplace github.com/denisaditya0/squill => " + repo + "\n"
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "schema_test_pkg.go"), src, 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(goBin, "build", "./...")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("generated code does not compile: %v\n%s\n--- source ---\n%s", err, out, src)
	}
}
