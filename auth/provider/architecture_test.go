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

// TestArchitecture_authProviderAvoidsDuplicateTransportAndDomainGlue guards
// the auth provider: it composes hex/auth adapters with config/session
// providers, Echo, and container glue, but never imports web/CSRF error or
// security middleware, models, Lua, MCP, TUI, or the CLI.
func TestArchitecture_authProviderAvoidsDuplicateTransportAndDomainGlue(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/provider" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/provider", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/labstack/echo/v5":                  true,
		"github.com/jordanbrauer/hex/auth":             true,
		"github.com/jordanbrauer/hex/auth/basic":       true,
		"github.com/jordanbrauer/hex/auth/file":        true,
		"github.com/jordanbrauer/hex/auth/http":        true,
		"github.com/jordanbrauer/hex/config":           true,
		"github.com/jordanbrauer/hex/container":        true,
		"github.com/jordanbrauer/hex/errors":           true,
		"github.com/jordanbrauer/hex/log":              true,
		"github.com/jordanbrauer/hex/provider":         true,
		"github.com/jordanbrauer/hex/session":          true,
		"github.com/jordanbrauer/hex/session/http":     true,
		"github.com/jordanbrauer/hex/session/provider": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/provider imports %q; only allowed adapter/provider glue packages are permitted", imp)
	}

	forbidden := []string{
		"github.com/jordanbrauer/hex/web",
		"github.com/jordanbrauer/hex/model",
		"github.com/jordanbrauer/hex/lua",
		"github.com/jordanbrauer/hex/mcp",
		"github.com/jordanbrauer/hex/tui",
		"github.com/jordanbrauer/hex/cmd",
	}

	for _, imp := range pkg.Imports {
		for _, prefix := range forbidden {
			if imp == prefix || strings.HasPrefix(imp, prefix+"/") {
				t.Errorf("auth/provider imports forbidden package %q", imp)
			}
		}
	}
}

// TestArchitecture_authCoreStaysIndependentOfRateLimitAndAdapters checks that
// the transport-free auth core imports only stdlib and hex/errors, never
// ratelimit or any guard/provider adapter.
func TestArchitecture_authCoreStaysIndependentOfRateLimitAndAdapters(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/auth")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json auth: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	for _, imp := range pkg.Imports {
		if imp == "github.com/jordanbrauer/hex/errors" {
			continue
		}

		if strings.Contains(strings.Split(imp, "/")[0], ".") {
			t.Errorf("auth core imports %q; only stdlib and hex/errors are allowed", imp)
		}
	}
}
