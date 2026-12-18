package crypt_test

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

// TestArchitecture_cryptCoreImportsOnlyStdlibAndErrors enforces that the
// transport-free crypt core never depends on config, providers, logging,
// transports, or other framework packages.
func TestArchitecture_cryptCoreImportsOnlyStdlibAndErrors(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/crypt" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/crypt", pkg.ImportPath)
	}

	for _, imp := range pkg.Imports {
		if imp == "github.com/jordanbrauer/hex/errors" {
			continue
		}

		if strings.Contains(strings.Split(imp, "/")[0], ".") {
			t.Errorf("crypt core imports non-stdlib package %q; only stdlib and hex/errors are allowed", imp)
		}
	}
}
