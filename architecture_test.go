package hex_test

import (
	"encoding/json"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// architecturePackage is the subset of `go list -json` this check needs.
type architecturePackage struct {
	ImportPath string
	Imports    []string
}

type architectureMetric struct {
	name string
	n    int
}

// architectureExceptions records intentional boundary exceptions. Keep every
// entry explicit and justified; remove it when the composition seam is fixed.
var architectureExceptions = map[string]string{}

// TestArchitecture_couplingAndBoundaries enforces doc-12's package boundary
// rules and reports the internal coupling baseline.
func TestArchitecture_couplingAndBoundaries(t *testing.T) {
	packages := loadArchitecturePackages(t)

	const modulePath = "github.com/jordanbrauer/hex"

	internal := make(map[string][]string, len(packages))

	for _, pkg := range packages {
		rel := strings.TrimPrefix(strings.TrimPrefix(pkg.ImportPath, modulePath), "/")
		if rel != "" && !strings.HasPrefix(pkg.ImportPath, modulePath+"/") {
			continue
		}

		for _, imp := range pkg.Imports {
			if !strings.HasPrefix(imp, modulePath) {
				continue
			}

			dep := strings.TrimPrefix(strings.TrimPrefix(imp, modulePath), "/")
			internal[rel] = append(internal[rel], dep)
		}
	}

	for rel, deps := range internal {
		sort.Strings(deps)
		internal[rel] = deps
	}

	checkArchitectureRules(t, internal)
	reportArchitectureCoupling(t, internal)
}

func loadArchitecturePackages(t *testing.T) []architecturePackage {
	t.Helper()

	cmd := exec.Command("go", "list", "-json", "./...")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -json ./...: %v", err)
	}

	dec := json.NewDecoder(strings.NewReader(string(out)))
	var packages []architecturePackage

	for dec.More() {
		var pkg architecturePackage
		if err := dec.Decode(&pkg); err != nil {
			t.Fatalf("decode go list output: %v", err)
		}

		packages = append(packages, pkg)
	}

	return packages
}

//nolint:gocognit // flat package-boundary rule switch; branches are independent policy entries.
func checkArchitectureRules(t *testing.T, internal map[string][]string) {
	t.Helper()

	for rel, deps := range internal {
		switch {
		case architectureExempt(rel):
			continue
		case rel == "view":
			if len(deps) > 0 {
				t.Errorf("view core must not import internal packages; imports: %v", deps)
			}

			continue
		case rel == "content":
			for _, dep := range deps {
				if dep != "view" {
					t.Errorf("content facade may only import view; imports: %v", deps)
				}
			}

			continue
		case rel == "repl":
			for _, dep := range deps {
				if dep != "tui" && dep != "tui/markup" && dep != "errors" {
					t.Errorf("repl core may only import errors/tui/tui/markup internally; imports: %v", deps)
				}
			}

			continue
		case rel == "tui" || strings.HasPrefix(rel, "tui/"):
			for _, dep := range deps {
				top := topLevel(dep)
				if top == "repl" || top == "lua" || top == "model" {
					t.Errorf("%s must stay generic; imports %s", rel, dep)
				}
			}
		}

		for _, dep := range deps {
			if reason := architectureViolation(rel, dep); reason != "" {
				t.Errorf("%s -> %s: %s", rel, dep, reason)
			}
		}
	}
}

func architectureExempt(rel string) bool {
	if rel == "" || rel == "provider" {
		return true
	}

	if rel == "site" || strings.HasPrefix(rel, "site/") {
		return true
	}

	if rel == "cmd" || strings.HasPrefix(rel, "cmd/") ||
		rel == "gen" || strings.HasPrefix(rel, "gen/") ||
		rel == "examples" || strings.HasPrefix(rel, "examples/") ||
		rel == "hextest" || rel == "webtest" || strings.HasPrefix(rel, "webtest/") {
		return true
	}

	if strings.HasSuffix(rel, "/provider") {
		return true
	}

	_, ok := architectureExceptions[rel]

	return ok
}

func architectureViolation(from, dep string) string {
	if sameTopLevel(from, dep) || isLuaAdapter(from) {
		return ""
	}

	// ADR-0036 makes hex/web's shared HTTP error boundary the single
	// normalization/problem writer projected by model/http; the adapter uses
	// web.Problem and returns errors to the server boundary instead of owning a
	// second problem format.
	if from == "model/http" && dep == "web" {
		return ""
	}

	top := topLevel(dep)
	if strings.HasSuffix(dep, "/provider") || dep == "provider" {
		return "core packages must not import provider glue; move wiring to a provider/adapter"
	}

	switch top {
	case "web", "mcp", "cli", "tui", "gen", "cmd":
		return "core packages must not import transport/UI/tooling packages"
	case "lua":
		return "non-Lua packages must not import the Lua runtime/bindings"
	}

	return ""
}

func isLuaAdapter(rel string) bool {
	return rel == "lua" || strings.HasPrefix(rel, "lua/") ||
		strings.HasSuffix(rel, "/lua") || strings.Contains(rel, "/lua/")
}

func sameTopLevel(a, b string) bool {
	return topLevel(a) == topLevel(b)
}

func topLevel(rel string) string {
	if i := strings.IndexByte(rel, '/'); i >= 0 {
		return rel[:i]
	}

	return rel
}

func reportArchitectureCoupling(t *testing.T, internal map[string][]string) {
	t.Helper()

	fanOut := make(map[string]int, len(internal))
	fanIn := make(map[string]int)

	for from, deps := range internal {
		fanOut[from] = len(deps)

		for _, dep := range deps {
			fanIn[dep]++
		}
	}

	var outRank, inRank []architectureMetric

	for name, n := range fanOut {
		outRank = append(outRank, architectureMetric{name, n})
	}

	for name, n := range fanIn {
		inRank = append(inRank, architectureMetric{name, n})
	}

	sortMetrics := func(ms []architectureMetric) {
		sort.Slice(ms, func(i, j int) bool {
			if ms[i].n != ms[j].n {
				return ms[i].n > ms[j].n
			}

			return ms[i].name < ms[j].name
		})
	}

	sortMetrics(outRank)
	sortMetrics(inRank)

	t.Logf("architecture baseline: %d internal packages with dependencies", len(internal))
	t.Logf("highest fan-out (internal deps): %s", formatMetrics(outRank, 8))
	t.Logf("highest fan-in (internal dependents): %s", formatMetrics(inRank, 8))
}

func formatMetrics(metrics []architectureMetric, limit int) string {
	var b strings.Builder

	for i, m := range metrics {
		if i >= limit {
			break
		}

		if i > 0 {
			b.WriteString(", ")
		}

		b.WriteString(m.name)
		b.WriteString(":")
		b.WriteString(strconv.Itoa(m.n))
	}

	return b.String()
}
