package authhttp_test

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

// TestArchitecture_authHTTPAdapterStaysOnAuthSessionBoundary guards the session
// HTTP adapter: it may depend on stdlib, Echo v5, hex/auth, hex/errors,
// hex/log, hex/ratelimit, hex/session, and hex/session/http, but never on
// web/CSRF, configuration, providers, models, Lua, or other transport packages,
// and it must not reimplement session or CSRF behavior.
func TestArchitecture_authHTTPAdapterStaysOnAuthSessionBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/http" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/http", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/labstack/echo/v5":              true,
		"github.com/jordanbrauer/hex/auth":         true,
		"github.com/jordanbrauer/hex/errors":       true,
		"github.com/jordanbrauer/hex/log":          true,
		"github.com/jordanbrauer/hex/ratelimit":    true,
		"github.com/jordanbrauer/hex/session":      true,
		"github.com/jordanbrauer/hex/session/http": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/http imports %q; only stdlib, echo/v5, hex/auth, hex/errors, hex/log, hex/ratelimit, hex/session, and hex/session/http are allowed", imp)
	}
}
