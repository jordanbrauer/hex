package sql_test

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

// TestArchitecture_policySQLStaysOnPolicyAndErrorsBoundary guards the SQL
// policy adapter: it may depend on stdlib, hex/errors, hex/policy, and the
// SQL driver's database/sql seam, but never on auth, web, Lua, model,
// providers, generators, or other framework packages.
func TestArchitecture_policySQLStaysOnPolicyAndErrorsBoundary(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/policy/sql" {
		t.Fatalf("ImportPath = %q, want github.com/jordanbrauer/hex/policy/sql", pkg.ImportPath)
	}

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/errors": true,
		"github.com/jordanbrauer/hex/policy": true,
	}

	for _, imp := range pkg.Imports {
		if allowed[imp] || strings.HasPrefix(imp, "github.com/doug-martin/goqu/v9") {
			continue
		}

		if !strings.Contains(strings.Split(imp, "/")[0], ".") {
			continue // standard library
		}

		t.Errorf("policy/sql imports %q; only stdlib, goqu, hex/errors, and hex/policy are allowed", imp)
	}
}
