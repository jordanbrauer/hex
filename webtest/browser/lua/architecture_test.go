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

func TestArchitecture_browserLuaImportsOnlyItsBindingBoundary(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/webtest/browser/lua")

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/lua":             true,
		"github.com/jordanbrauer/hex/webtest":         true,
		"github.com/jordanbrauer/hex/webtest/browser": true,
		"github.com/jordanbrauer/hex/webtest/lua":     true,
	}

	for _, imp := range pkg.Imports {
		if !strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			continue
		}

		if !allowed[imp] {
			t.Errorf("webtest/browser/lua imports disallowed hex package %q", imp)
		}
	}

	for _, forbidden := range []string{
		"github.com/jordanbrauer/hex/webtest/browser/chromedp",
		"github.com/jordanbrauer/hex/bdd",
		"github.com/jordanbrauer/hex/bdd/lua",
	} {
		for _, imp := range pkg.Imports {
			if imp == forbidden || strings.HasPrefix(imp, forbidden+"/") {
				t.Errorf("webtest/browser/lua production package must not import %q", imp)
			}
		}
	}
}

func TestArchitecture_browserLuaEmbedsNoProductionAcceptanceOrDocsAssets(t *testing.T) {
	entries, err := exec.Command("go", "list", "-f", "{{range .EmbedPatterns}}{{.}} {{end}}", "github.com/jordanbrauer/hex/webtest/browser/lua").Output()
	if err != nil {
		t.Fatalf("go list embed patterns: %v", err)
	}

	patterns := strings.Fields(string(entries))
	if len(patterns) != 0 {
		t.Errorf("production webtest/browser/lua embeds %v; keep it reflection-free over webtest/lua", patterns)
	}
}
