package csrf_test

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

// TestArchitecture_csrfAdapterStaysInWebBoundary guards the CSRF adapter: it
// may depend on stdlib, Echo v5, hex/errors, hex/session, hex/session/http, and
// hex/web, but never on auth, config, providers, models, Lua, or container glue.
func TestArchitecture_csrfAdapterStaysInWebBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/web/csrf" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/web/csrf", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/labstack/echo/v5":              true,
		"github.com/jordanbrauer/hex/errors":       true,
		"github.com/jordanbrauer/hex/session":      true,
		"github.com/jordanbrauer/hex/session/http": true,
		"github.com/jordanbrauer/hex/web":          true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("web/csrf imports %q; only stdlib, echo/v5, hex/errors, hex/session, hex/session/http, and hex/web are allowed", imp)
	}
}
