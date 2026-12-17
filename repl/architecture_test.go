package repl_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

type architecturePackage struct {
	ImportPath string
	Imports    []string
}

func TestArchitecture_replCoreDependencyBoundaries(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/repl")

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json repl: %v", err)
	}

	var pkg architecturePackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/repl" {
		t.Fatalf("import path = %q, want repl", pkg.ImportPath)
	}

	allowedInternal := map[string]bool{
		"github.com/jordanbrauer/hex/tui":        true,
		"github.com/jordanbrauer/hex/tui/markup": true,
	}

	for _, imp := range pkg.Imports {
		if !strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			continue
		}

		if !allowedInternal[imp] {
			t.Errorf("repl core must not import internal package %q", imp)
		}
	}
}
