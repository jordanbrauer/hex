package modellua_test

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

func decodeListing(t *testing.T, out []byte) listedPackage {
	t.Helper()

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	return pkg
}

func TestArchitecture_modelLuaAdapterImportsOnlyItsBoundary(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", ".").Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	pkg := decodeListing(t, out)
	allowedHex := map[string]bool{
		"github.com/jordanbrauer/hex/lua":                     true,
		"github.com/jordanbrauer/hex/model":                   true,
		"github.com/jordanbrauer/hex/model/internal/luafield": true,
		"github.com/jordanbrauer/hex/str":                     true,
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			if !allowedHex[imp] {
				t.Errorf("model/lua imports disallowed hex package %q", imp)
			}

			if strings.Contains(imp, "/provider") {
				t.Errorf("model/lua imports provider glue %q", imp)
			}

			continue
		}

		switch {
		case imp == "net/http":
			t.Errorf("model/lua imports forbidden HTTP package %q", imp)
		case strings.HasPrefix(imp, "github.com/yuin/gopher-lua"):
			t.Errorf("model/lua imports gopher-lua directly; use hex/lua descriptors")
		}
	}
}

func TestArchitecture_modelCoreDoesNotImportLua(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/model").Output()
	if err != nil {
		t.Fatalf("go list -json model: %v", err)
	}

	pkg := decodeListing(t, out)

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/lua") {
			t.Errorf("model core imports Lua package %q", imp)
		}

		if strings.Contains(imp, "model/lua") {
			t.Errorf("model core imports Lua adapter %q", imp)
		}
	}
}
