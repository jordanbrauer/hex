package markup_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// architecturePackage is the subset of `go list -json` this check needs.
type architecturePackage struct {
	ImportPath string
	Imports    []string
}

func TestArchitecture_markupStaysFreeOfInternalApplicationImports(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/tui/markup")

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json tui/markup: %v", err)
	}

	var pkg architecturePackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	if pkg.ImportPath != "github.com/jordanbrauer/hex/tui/markup" {
		t.Fatalf("import path = %q, want tui/markup", pkg.ImportPath)
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			t.Errorf("tui/markup must not import internal package %q", imp)
		}
	}
}
