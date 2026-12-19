package file_test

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

// TestArchitecture_sessionFileStoreStaysOnSessionBoundary guards the file
// session driver: it may depend on stdlib, hex/errors, and hex/session, but
// never on HTTP/web, auth, config, providers, logging, models, or Lua.
func TestArchitecture_sessionFileStoreStaysOnSessionBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/session/file" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/session/file", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/errors":  true,
		"github.com/jordanbrauer/hex/session": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("session/file imports %q; only stdlib, hex/errors, and hex/session are allowed", imp)
	}
}
