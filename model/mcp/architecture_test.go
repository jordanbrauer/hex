package modelmcp_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestArchitecture_modelMCPDirectlyProjectsWithoutBridgeOrProvider(t *testing.T) {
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

	allowedHex := map[string]bool{
		"github.com/jordanbrauer/hex/errors":                   true,
		"github.com/jordanbrauer/hex/log":                      true,
		"github.com/jordanbrauer/hex/model":                    true,
		"github.com/jordanbrauer/hex/model/internal/httpfield": true,
		"github.com/jordanbrauer/hex/str":                      true,
	}

	sawMCPGo := false

	for _, imp := range pkg.Imports {
		if strings.HasPrefix(imp, "github.com/jordanbrauer/hex/") {
			if !allowedHex[imp] {
				t.Errorf("model/mcp imports disallowed hex package %q", imp)
			}

			if strings.Contains(imp, "/provider") {
				t.Errorf("model/mcp imports provider glue %q", imp)
			}

			continue
		}

		if strings.HasPrefix(imp, "github.com/mark3labs/mcp-go/") {
			sawMCPGo = true
		}

		switch imp {
		case "net/http", "github.com/jordanbrauer/hex/model/http", "github.com/jordanbrauer/hex/web", "github.com/jordanbrauer/hex/mcp":
			t.Errorf("model/mcp imports forbidden HTTP/bridge package %q", imp)
		}

		if strings.Contains(strings.ToLower(imp), "/huma") || strings.Contains(strings.ToLower(imp), "huma/") {
			t.Errorf("model/mcp imports forbidden Huma bridge package %q", imp)
		}
	}

	if !sawMCPGo {
		t.Error("model/mcp does not register on the existing mcp-go server")
	}
}

func TestArchitecture_repoHasNoExternalMCPBridgeDependency(t *testing.T) {
	goMod, err := os.ReadFile("../../go.mod")
	if err != nil {
		t.Fatalf("read go.mod: %v", err)
	}

	goSum, err := os.ReadFile("../../go.sum")
	if err != nil {
		t.Fatalf("read go.sum: %v", err)
	}

	for name, data := range map[string][]byte{"go.mod": goMod, "go.sum": goSum} {
		lower := strings.ToLower(string(data))
		for _, banned := range []string{"danielgtaylor/huma", "/huma", "huma/", "mcp-bridge", "mcpbridge"} {
			if strings.Contains(lower, banned) {
				t.Errorf("%s declares forbidden MCP bridge dependency token %q", name, banned)
			}
		}
	}
}
