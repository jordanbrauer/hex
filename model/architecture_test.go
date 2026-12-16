package model_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestArchitecture_modelCoreAvoidsTransportAndProviderImports(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg struct {
		ImportPath string
		Imports    []string
	}

	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	allowedHex := map[string]bool{
		"github.com/jordanbrauer/hex/errors":   true,
		"github.com/jordanbrauer/hex/str":      true,
		"github.com/jordanbrauer/hex/validate": true,
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			if !allowedHex[imp] {
				t.Errorf("model core imports disallowed hex package %q", imp)
			}

			continue
		}

		if strings.Contains(imp, "/provider") {
			t.Errorf("model core imports provider package %q", imp)
		}

		top := imp
		if i := strings.IndexByte(imp, '/'); i >= 0 {
			top = imp[:i]
		}

		switch top {
		case "web", "lua", "cli", "mcp", "tui", "gen", "cmd":
			t.Errorf("model core imports transport/UI package %q", imp)
		}
	}
}
