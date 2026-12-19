package frontend_test

import (
	_ "embed"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

//go:embed testdata/csrf_runtime.js
var csrfRuntimeScript string

func TestGenerate_jsCSRFHelpersHookHTMXFetchAndXSRFAtRuntime(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not installed; JS helper runtime check skipped")
	}

	dir := project(t)
	generate(t, dir, false)

	scriptDir := t.TempDir()
	script := filepath.Join(scriptDir, "csrf_runtime.js")
	if err := os.WriteFile(script, []byte(csrfRuntimeScript), 0o600); err != nil {
		t.Fatalf("write runtime script: %v", err)
	}

	// web/package.json declares "type": "module", so copy the generated plain
	// script beside the CommonJS runtime harness to load it with require().
	module := filepath.Join(scriptDir, "csrf.js")
	if err := os.WriteFile(module, []byte(readFile(t, dir, "web/resources/js/csrf.js")), 0o600); err != nil {
		t.Fatalf("write csrf module copy: %v", err)
	}
	cmd := exec.Command(node, script) //nolint:gosec // G204: fixed test script and generated module path
	cmd.Env = append(os.Environ(), "CSRF_MODULE="+module)

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("node csrf runtime check: %v\n%s", err, out)
	}

	if !strings.Contains(string(out), "csrf helpers ok") {
		t.Errorf("node csrf runtime output = %q, want csrf helpers ok", out)
	}
}

// Ensure the generated JS helper has no embedded concrete token literal and
// never logs token values.
func TestGenerate_jsCSRFHelpersAreStaticAndQuiet(t *testing.T) {
	dir := project(t)
	generate(t, dir, false)

	source := readFile(t, dir, "web/resources/js/csrf.js")
	for _, want := range []string{"meta[name=\"csrf-token\"]", "__Host-XSRF-TOKEN", "X-CSRF-Token", "X-XSRF-TOKEN"} {
		if !strings.Contains(source, want) {
			t.Errorf("csrf.js missing %q:\n%s", want, source)
		}
	}

	for _, unwanted := range []string{"console.log", "console.debug", "csrfToken +", "token +"} {
		if strings.Contains(source, unwanted) {
			t.Errorf("csrf.js unexpectedly contains %q:\n%s", unwanted, source)
		}
	}
}
