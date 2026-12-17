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

func TestArchitecture_replCoreHasNoLuaModelOrProviderImports(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/repl")

	allowedInternal := map[string]bool{
		"github.com/jordanbrauer/hex/errors":     true,
		"github.com/jordanbrauer/hex/tui":        true,
		"github.com/jordanbrauer/hex/tui/markup": true,
	}

	for _, imp := range pkg.Imports {
		switch {
		case strings.HasPrefix(imp, "github.com/jordanbrauer/hex/lua"):
			t.Errorf("repl core must not import Lua runtime/bindings: %s", imp)
		case strings.HasPrefix(imp, "github.com/jordanbrauer/hex/model"):
			t.Errorf("repl core must not import model packages: %s", imp)
		case strings.HasSuffix(imp, "/provider") || imp == "github.com/jordanbrauer/hex/provider":
			t.Errorf("repl core must not import provider glue: %s", imp)
		case strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") && !allowedInternal[imp]:
			t.Errorf("repl core must only import errors/tui/tui/markup internally: %s", imp)
		}
	}
}

func TestArchitecture_luaAdapterOwnsRuntimeImportsAndAvoidsBusinessPackages(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/repl/lua")

	var importsCore, importsLua bool

	for _, imp := range pkg.Imports {
		switch imp {
		case "github.com/jordanbrauer/hex/repl":
			importsCore = true
		case "github.com/jordanbrauer/hex/lua",
			"github.com/jordanbrauer/hex/lua/repl",
			"github.com/jordanbrauer/hex/lua/teal":
			importsLua = true
		}

		for _, forbidden := range []string{
			"github.com/jordanbrauer/hex/model",
			"github.com/jordanbrauer/hex/web",
			"github.com/jordanbrauer/hex/mcp",
			"github.com/jordanbrauer/hex/cli",
		} {
			if imp == forbidden || strings.HasPrefix(imp, forbidden+"/") {
				t.Errorf("repl/lua adapter should stay a UI/eval adapter, not import %s", imp)
			}
		}

		if strings.HasSuffix(imp, "/provider") || imp == "github.com/jordanbrauer/hex/provider" {
			t.Errorf("repl/lua adapter must not import provider glue: %s", imp)
		}
	}

	if !importsCore {
		t.Error("repl/lua adapter must adapt to hex/repl")
	}

	if !importsLua {
		t.Error("repl/lua adapter must own the Lua runtime/evaluator imports")
	}
}
