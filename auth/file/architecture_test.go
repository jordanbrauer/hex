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

// TestArchitecture_fileProviderStaysTransportFree guards the htpasswd provider:
// it may depend on stdlib, hex/auth, hex/errors, hex/hash, and x/crypto/bcrypt,
// but never on HTTP/web, sessions, rate limiting, configuration, providers, or
// other transport/glue packages.
func TestArchitecture_fileProviderStaysTransportFree(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/file" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/file", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/auth":   true,
		"github.com/jordanbrauer/hex/errors": true,
		"github.com/jordanbrauer/hex/hash":   true,
		"golang.org/x/crypto/bcrypt":         true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/file imports %q; only stdlib, hex/auth, hex/errors, hex/hash, and x/crypto/bcrypt are allowed", imp)
	}
}
