package webratelimit_test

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

// TestArchitecture_webRatelimitStaysGeneric guards the HTTP rate-limit
// adapter: it may depend on stdlib, Echo v5, hex/errors, and hex/ratelimit, but
// never on web, auth, config, providers, models, Lua, or container glue.
func TestArchitecture_webRatelimitStaysGeneric(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/web/ratelimit" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/web/ratelimit", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/labstack/echo/v5":           true,
		"github.com/jordanbrauer/hex/errors":    true,
		"github.com/jordanbrauer/hex/ratelimit": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("web/ratelimit imports %q; only stdlib, echo/v5, hex/errors, and hex/ratelimit are allowed", imp)
	}
}
