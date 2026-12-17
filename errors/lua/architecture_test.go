package lua_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestArchitecture_errorsLuaStaysOnTheLuaConversionBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/errors/lua")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json: %v", err)
	}

	var pkg struct {
		Imports []string
	}

	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/errors":   true,
		"github.com/jordanbrauer/hex/lua":      true,
		"github.com/jordanbrauer/hex/lua/conv": true,
	}

	forbidden := []string{
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/cli",
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/lua/teal",
		"github.com/jordanbrauer/hex/lua/fennel",
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") && !allowed[imp] {
			t.Errorf("errors/lua imports disallowed hex package %q", imp)
		}

		if strings.Contains(imp, "/provider") || strings.HasSuffix(imp, "/provider") {
			t.Errorf("errors/lua imports provider glue %q", imp)
		}

		for _, prefix := range forbidden {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				t.Errorf("errors/lua imports transport/core package %q", imp)
			}
		}
	}
}
