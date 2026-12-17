package errors_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestArchitecture_errorsPackageIsSelfContained(t *testing.T) {
	cmd := exec.Command("go", "list", "-json", ".")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	var pkg struct {
		ImportPath string
		Imports    []string
	}

	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			t.Errorf("hex/errors must not import another hex package, found %q", imp)
		}

		if strings.Contains(imp, "/provider") {
			t.Errorf("hex/errors must stay provider-free, found import %q", imp)
		}

		switch imp {
		case "github.com/labstack/echo/v5", "github.com/Oudwins/zog":
			t.Errorf("hex/errors must not import transport or validation adapters, found %q", imp)
		}
	}
}
