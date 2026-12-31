package hex_test

import (
	"bytes"
	"os"
	"os/exec"
	"sort"
	"testing"

	"golang.org/x/mod/module"
)

func TestModuleZipPaths_rejectsInvalidFileNames(t *testing.T) {
	invalid := []string{
		".backlog/tasks/task-105 - cmd-hex-`hex-make-lua`-scaffolding-bindings-docs-page.md",
		".backlog/tasks/task-134 - docs-reference-—-core-runtime-app-container-provider-build-env-log.md",
	}

	for _, path := range invalid {
		if errs := invalidModuleZipPaths([]string{path}); len(errs) == 0 {
			t.Errorf("invalidModuleZipPaths(%q) = none, want an invalid-char error", path)
		}
	}
}

func TestModuleZipPaths_trackedFilesAreValid(t *testing.T) {
	paths := trackedPaths(t)
	if len(paths) == 0 {
		t.Fatal("git ls-files listed no tracked paths")
	}

	if errs := invalidModuleZipPaths(paths); len(errs) > 0 {
		t.Errorf("tracked paths cannot be packed into a Go module zip:\n%v", errs)
	}
}

func trackedPaths(t *testing.T) []string {
	t.Helper()

	if _, err := os.Stat(".git"); err != nil {
		t.Skipf("not in a git worktree: %v", err)
	}

	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files -z: %v", err)
	}

	var paths []string
	for _, path := range bytes.Split(out, []byte{0}) {
		if len(path) > 0 {
			paths = append(paths, string(path))
		}
	}

	return paths
}

func invalidModuleZipPaths(paths []string) []string {
	var invalid []string

	for _, path := range paths {
		if err := module.CheckFilePath(path); err != nil {
			invalid = append(invalid, err.Error())
		}
	}

	sort.Strings(invalid)

	return invalid
}
