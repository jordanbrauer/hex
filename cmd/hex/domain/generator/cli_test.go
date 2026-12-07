package generator_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// chdirProject writes a go.mod into a fresh temp dir, chdirs there, and
// returns the dir. ProjectRoot resolves from the working directory, so
// every module-path case goes through it.
func chdirProject(t *testing.T, gomod string) string {
	t.Helper()

	dir := t.TempDir()

	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(gomod), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)

	return dir
}

// TestProjectRoot_readsModulePath proves ProjectRoot walks up from a
// nested directory to the go.mod and reports both its location and the
// module path declared there.
func TestProjectRoot_readsModulePath(t *testing.T) {
	src := `module github.com/example/app

go 1.26

require github.com/jordanbrauer/hex v0.0.0
`

	dir := chdirProject(t, src)
	nested := filepath.Join(dir, "a", "b", "c")

	if err := os.MkdirAll(nested, 0o750); err != nil {
		t.Fatal(err)
	}

	t.Chdir(nested)

	root, mod, err := generator.ProjectRoot()
	if err != nil {
		t.Fatalf("ProjectRoot: %v", err)
	}

	// Resolve symlinks (macOS /var → /private/var) on both sides.
	wantRoot, _ := filepath.EvalSymlinks(dir)
	gotRoot, _ := filepath.EvalSymlinks(root)

	if wantRoot != gotRoot {
		t.Errorf("root = %q, want %q", gotRoot, wantRoot)
	}

	if mod != "github.com/example/app" {
		t.Errorf("module = %q, want github.com/example/app", mod)
	}
}

// TestProjectRoot_missingModuleDirective proves a go.mod without a
// module directive surfaces as an error rather than an empty path.
func TestProjectRoot_missingModuleDirective(t *testing.T) {
	chdirProject(t, "go 1.26\n")

	if _, _, err := generator.ProjectRoot(); err == nil {
		t.Errorf("expected error for missing module directive")
	}
}

func TestProjectRoot_notFound(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	if _, _, err := generator.ProjectRoot(); err == nil {
		t.Errorf("expected error when no go.mod is present")
	}
}

// -- Flags.Options ----------------------------------------------------------

func TestFlagsOptions_rejectsUnknownFormat(t *testing.T) {
	if _, err := (generator.Flags{Format: "yaml"}).Options(); err == nil {
		t.Errorf("expected an error for --format yaml")
	}
}

func TestFlagsOptions_defaultsToText(t *testing.T) {
	f := generator.Flags{}
	if _, err := f.Options(); err != nil {
		t.Fatalf("Options: %v", err)
	}
}
