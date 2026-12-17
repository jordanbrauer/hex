package repl_test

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

func TestArchitecture_replCoreDependencyBoundaries(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/repl")

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json repl: %v", err)
	}

	var pkg architecturePackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/repl" {
		t.Fatalf("import path = %q, want repl", pkg.ImportPath)
	}

	allowedInternal := map[string]bool{
		"github.com/jordanbrauer/hex/errors":     true,
		"github.com/jordanbrauer/hex/tui":        true,
		"github.com/jordanbrauer/hex/tui/markup": true,
	}

	for _, imp := range pkg.Imports {
		if isForbiddenCoreImport(imp) {
			t.Errorf("repl core must not import model, Lua, provider, transport, or database packages: %q", imp)
		}

		if !strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			continue
		}

		if !allowedInternal[imp] {
			t.Errorf("repl core must not import internal package %q", imp)
		}
	}
}

// isForbiddenCoreImport reports imports explicitly outside the REPL core's
// model/Lua/provider/transport/database boundaries.
func isForbiddenCoreImport(imp string) bool {
	for _, forbidden := range []string{
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/provider",
		"github.com/jordanbrauer/hex/repl/lua",
		"github.com/jordanbrauer/hex/repl/provider",
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/cli",
		"github.com/labstack/",
	} {
		if imp == forbidden || strings.HasPrefix(imp, forbidden+"/") ||
			(strings.HasSuffix(forbidden, "/") && strings.HasPrefix(imp, forbidden)) {
			return true
		}
	}

	switch imp {
	case "net/http", "database/sql":
		return true
	default:
		return false
	}
}
