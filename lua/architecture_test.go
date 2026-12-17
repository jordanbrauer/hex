package lua_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

type architecturePackage struct {
	ImportPath string
	Imports    []string
}

func listArchitecturePackage(t *testing.T, path string) architecturePackage {
	t.Helper()

	//nolint:gosec // G204: path is a fixed hex package import path supplied by tests.
	out, err := exec.Command("go", "list", "-json", path).Output()
	if err != nil {
		t.Fatalf("go list -json %s: %v", path, err)
	}

	var pkg architecturePackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output for %s: %v", path, err)
	}

	return pkg
}

func TestArchitecture_luaErrorSeamStaysInsideRuntimeAndAdapters(t *testing.T) {
	allowed := map[string][]string{
		"github.com/jordanbrauer/hex/lua": {
			"github.com/jordanbrauer/hex/errors",
			"github.com/jordanbrauer/hex/lua/conv",
			"github.com/jordanbrauer/hex/lua/fennel",
			"github.com/jordanbrauer/hex/lua/teal",
		},
		"github.com/jordanbrauer/hex/view/lua": {
			"github.com/jordanbrauer/hex/lua",
			"github.com/jordanbrauer/hex/lua/conv",
			"github.com/jordanbrauer/hex/view",
		},
		"github.com/jordanbrauer/hex/site/lua": {
			"github.com/jordanbrauer/hex/lua",
			"github.com/jordanbrauer/hex/lua/conv",
			"github.com/jordanbrauer/hex/site/hooks",
		},
	}

	forbidden := []string{
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/cli",
		"github.com/jordanbrauer/hex/model",
	}

	for path, allowedImports := range allowed {
		t.Run(path, func(t *testing.T) {
			checkArchitectureImports(t, path, allowedImports, forbidden)
		})
	}
}

func checkArchitectureImports(t *testing.T, path string, allowedImports, forbidden []string) {
	t.Helper()

	pkg := listArchitecturePackage(t, path)
	allow := map[string]bool{}

	for _, imp := range allowedImports {
		allow[imp] = true
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") && !allow[imp] {
			t.Errorf("%s imports disallowed hex package %q", path, imp)
		}

		if strings.Contains(imp, "/provider") || strings.HasSuffix(imp, "/provider") {
			t.Errorf("%s imports provider glue %q", path, imp)
		}

		if matchesAnyPrefix(imp, forbidden) {
			t.Errorf("%s imports transport/core package %q", path, imp)
		}
	}
}

func matchesAnyPrefix(imp string, prefixes []string) bool {
	for _, prefix := range prefixes {
		if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
			return true
		}
	}

	return false
}
