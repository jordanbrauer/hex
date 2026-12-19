package modelauthz_test

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestArchitecture_modelAuthzAdapterStaysOnAuthModelBoundary(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", ".").Output()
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

	allowed := map[string]bool{
		"github.com/jordanbrauer/hex/auth":   true,
		"github.com/jordanbrauer/hex/errors": true,
		"github.com/jordanbrauer/hex/model":  true,
	}

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			if !allowed[imp] {
				t.Errorf("model/authz imports disallowed hex package %q", imp)
			}

			if strings.Contains(imp, "/provider") {
				t.Errorf("model/authz imports provider glue %q", imp)
			}

			continue
		}

		if strings.Contains(strings.Split(imp, "/")[0], ".") {
			t.Errorf("model/authz imports non-stdlib package %q; only stdlib, hex/auth, hex/errors, and hex/model are allowed", imp)
		}
	}
}
