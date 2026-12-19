package basic_test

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

// TestArchitecture_basicGuardAvoidsSessionAndProviderGlue guards the Basic auth
// adapter: it may depend on stdlib, Echo v5, hex/auth, hex/errors, and hex/log,
// but never on sessions, CSRF/web, rate limiting, configuration, or provider
// wiring.
func TestArchitecture_basicGuardAvoidsSessionAndProviderGlue(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/basic" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/basic", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/labstack/echo/v5":        true,
		"github.com/jordanbrauer/hex/auth":   true,
		"github.com/jordanbrauer/hex/errors": true,
		"github.com/jordanbrauer/hex/log":    true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/basic imports %q; only stdlib, echo/v5, hex/auth, hex/errors, and hex/log are allowed", imp)
	}
}
