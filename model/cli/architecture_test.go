package modelcli_test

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

func decodeListing(t *testing.T, out []byte) listedPackage {
	t.Helper()

	var pkg listedPackage
	if err := json.Unmarshal(out, &pkg); err != nil {
		t.Fatalf("decode go list output: %v", err)
	}

	return pkg
}

func TestArchitecture_modelCLIProjectsCobraWithoutTransportOrProviderGlue(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", ".").Output()
	if err != nil {
		t.Fatalf("go list -json .: %v", err)
	}

	pkg := decodeListing(t, out)
	allowedHex := map[string]bool{
		"github.com/jordanbrauer/hex/model":                   true,
		"github.com/jordanbrauer/hex/model/internal/clifield": true,
	}

	sawCobra := false

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			if !allowedHex[imp] {
				t.Errorf("model/cli imports disallowed hex package %q", imp)
			}

			if strings.Contains(imp, "/provider") {
				t.Errorf("model/cli imports provider glue %q", imp)
			}

			continue
		}

		if imp == "github.com/spf13/cobra" || imp == "github.com/spf13/pflag" {
			sawCobra = true
		}

		if imp == "net/http" {
			t.Errorf("model/cli imports forbidden HTTP package %q", imp)
		}
	}

	if !sawCobra {
		t.Error("model/cli does not build on existing Cobra/pflag")
	}
}

func TestArchitecture_modelCoreStaysCobraFree(t *testing.T) {
	out, err := exec.Command("go", "list", "-json", "github.com/jordanbrauer/hex/model").Output()
	if err != nil {
		t.Fatalf("go list -json model: %v", err)
	}

	pkg := decodeListing(t, out)

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/spf13/") {
			t.Errorf("model core imports Cobra/pflag package %q", imp)
		}

		if strings.Contains(imp, "model/cli") {
			t.Errorf("model core imports CLI adapter %q", imp)
		}
	}
}
