package lua_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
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

func TestArchitecture_webtestLuaImportsOnlyItsBindingBoundary(t *testing.T) {
	pkg := listPackage(t, "github.com/jordanbrauer/hex/webtest/lua")

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/lua":             true,
		"github.com/jordanbrauer/hex/lua/conv":        true,
		"github.com/jordanbrauer/hex/webtest":         true,
		"github.com/jordanbrauer/hex/webtest/browser": true,
	}

	for _, imp := range pkg.Imports {
		if !strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			continue
		}

		if !allowed[imp] {
			t.Errorf("webtest/lua imports disallowed hex package %q", imp)
		}
	}
}

func TestArchitecture_webtestCoreAndBrowserStayFreeOfLua(t *testing.T) {
	for _, path := range []string{
		"github.com/jordanbrauer/hex/webtest",
		"github.com/jordanbrauer/hex/webtest/browser",
	} {
		t.Run(path, func(t *testing.T) {
			pkg := listPackage(t, path)

			for _, imp := range pkg.Imports {
				if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/lua") ||
					strings.HasPrefix(imp, "github.com/jordanbrauer/hex/bdd") ||
					strings.HasPrefix(imp, "github.com/jordanbrauer/hex/webtest/lua") {
					t.Errorf("%s imports Lua/BDD adapter %q; keep the seam in webtest/lua", path, imp)
				}
			}
		})
	}
}

func TestArchitecture_webtestLuaEmbedsNoAcceptanceAssets(t *testing.T) {
	targets := productionEmbedTargets(t)
	if len(targets) == 0 {
		t.Fatal("found no embedded docs/stub assets in webtest/lua production sources")
	}

	for _, target := range targets {
		if strings.Contains(target, "testdata") || strings.Contains(target, "features") {
			t.Errorf("webtest/lua embeds acceptance asset %q; acceptance assets belong to caller-supplied test FS trees, not the production binding", target)
		}
	}
}

// productionEmbedTargets collects every path named by a //go:embed directive
// in the package's non-test Go files.
func productionEmbedTargets(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read webtest/lua package dir: %v", err)
	}

	var targets []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		targets = append(targets, embedTargetsFromFile(t, name)...)
	}

	return targets
}

func embedTargetsFromFile(t *testing.T, name string) []string {
	t.Helper()

	source, err := os.ReadFile(filepath.Clean(name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}

	var targets []string

	for _, line := range strings.Split(string(source), "\n") {
		rest, ok := strings.CutPrefix(strings.TrimSpace(line), "//go:embed ")
		if !ok {
			continue
		}

		fields := strings.Fields(rest)
		if len(fields) == 0 {
			t.Errorf("%s has an empty //go:embed directive", name)

			continue
		}

		targets = append(targets, fields...)
	}

	return targets
}
