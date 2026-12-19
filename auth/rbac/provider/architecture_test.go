package provider_test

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

// TestArchitecture_rbacProviderStaysOnConfiguredAdapterBoundary guards the RBAC
// provider: it may compose config/db/policy SQL with the RBAC/auth service
// packages and container/log/error glue, but never transports (Echo/web/
// session), models, Lua/MCP/TUI/CLI, generators, or direct Casbin packages.
func TestArchitecture_rbacProviderStaysOnConfiguredAdapterBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/rbac/provider" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/rbac/provider", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/auth/rbac":  true,
		"github.com/jordanbrauer/hex/config":     true,
		"github.com/jordanbrauer/hex/container":  true,
		"github.com/jordanbrauer/hex/errors":     true,
		"github.com/jordanbrauer/hex/log":        true,
		"github.com/jordanbrauer/hex/policy":     true,
		"github.com/jordanbrauer/hex/policy/sql": true,
		"github.com/jordanbrauer/hex/provider":   true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/rbac/provider imports %q; only stdlib and config/db/policy/RBAC/provider glue are allowed", imp)
	}

	forbidden := []string{
		"github.com/labstack/echo/v5",
		"github.com/casbin/casbin/v2",
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/session",
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/tui",
		"github.com/jordanbrauer/hex/cmd",
		"github.com/jordanbrauer/hex/gen",
	}

	for _, imp := range pkg.Imports {
		for _, prefix := range forbidden {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				t.Errorf("auth/rbac/provider imports forbidden package %q", imp)
			}
		}
	}
}
