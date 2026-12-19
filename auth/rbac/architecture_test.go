package rbac_test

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

// TestArchitecture_rbacStaysOnAuthPolicyErrorsBoundary guards the RBAC core:
// it may depend on stdlib, hex/auth, hex/errors, and hex/policy, but never on
// web, session, model, Lua, providers, generators, database glue, or Casbin
// directly.
func TestArchitecture_rbacStaysOnAuthPolicyErrorsBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/auth/rbac" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/auth/rbac", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/auth":   true,
		"github.com/jordanbrauer/hex/errors": true,
		"github.com/jordanbrauer/hex/policy": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("auth/rbac imports %q; only stdlib, hex/auth, hex/errors, and hex/policy are allowed", imp)
	}
}
