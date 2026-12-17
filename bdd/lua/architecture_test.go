package lua_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

type listedPackage struct {
	ImportPath string
	Imports    []string
}

func listPackage(t *testing.T, path string) listedPackage {
	t.Helper()

	//nolint:gosec // G204: path is a fixed hex package import path supplied by tests.
	out, err := exec.Command("go", "list", "-json", path).Output()
	if err != nil {
		t.Fatalf("go list -json %s: %v", path, err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output for %s: %v", path, err)
	}

	return pkg
}

func TestArchitecture_bddLuaImportsOnlyAuthoringBoundary(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/bdd/lua")

	allowed := []string{
		"github.com/jordanbrauer/hex/bdd",
		"github.com/jordanbrauer/hex/errors/lua",
		"github.com/jordanbrauer/hex/log",
		"github.com/jordanbrauer/hex/log/lua",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/lua/fennel",
		"github.com/jordanbrauer/hex/lua/teal",
	}

	for _, imp := range pkg.Imports {
		if !strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			continue
		}

		ok := false

		for _, prefix := range allowed {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				ok = true

				break
			}
		}

		if !ok {
			t.Errorf("bdd/lua imports disallowed hex package %q", imp)
		}
	}
}

func TestArchitecture_bddCoreDoesNotImportLua(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/bdd")

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/lua") ||
			strings.HasPrefix(imp, "github.com/jordanbrauer/hex/bdd/lua") {
			t.Errorf("bdd core imports Lua adapter or runtime %q; keep it in bdd/lua", imp)
		}
	}
}
