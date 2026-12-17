package framework_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/gen/framework"
)

// TestCatalog_listsEveryDescriptorBackedModuleInRequireOrder pins the framework
// catalogue's membership, order, and stub targets: the targets are where the
// committed <pkg>/lua/<module>.d.tl files live, so a change here is a decision
// about the repository layout, not an incidental detail.
func TestCatalog_listsEveryDescriptorBackedModuleInRequireOrder(t *testing.T) {
	want := []string{
		"ai", "bdd", "cache", "config", "db", "disk", "env", "errors", "events",
		"i18n", "log", "policy", "queue", "search", "site", "webtest",
	}

	entries := framework.Catalog()
	if len(entries) != len(want) {
		t.Fatalf("Catalog has %d entries, want %d", len(entries), len(want))
	}

	for i, entry := range entries {
		if entry.Module == nil {
			t.Fatalf("entry %d has no module constructor", i+1)
		}

		module := entry.Module()

		if module.Name != want[i] {
			t.Errorf("entry %d is %q, want %q", i+1, module.Name, want[i])
		}

		wantTarget := filepath.Join(module.Name, "lua", module.Name+".d.tl")
		if entry.Target != wantTarget {
			t.Errorf("%s target = %q, want %q", module.Name, entry.Target, wantTarget)
		}
	}
}

// TestCatalog_returnsAFreshSlice proves a consumer can append its own entries
// without mutating the framework catalogue of a later caller.
func TestCatalog_returnsAFreshSlice(t *testing.T) {
	first := framework.Catalog()
	first[0] = gen.Entry{}

	second := framework.Catalog()
	if second[0].Module == nil {
		t.Fatal("Catalog shares its backing array between calls")
	}
}

// TestReadOnly_isTheFrameworkCatalogueWithoutTargets proves an application's
// base catalogue references exactly the framework's modules, in the same order,
// as read-only entries: `gen lua` must never rewrite a framework stub from an
// application catalogue.
func TestReadOnly_isTheFrameworkCatalogueWithoutTargets(t *testing.T) {
	catalog := framework.Catalog()
	readOnly := framework.ReadOnly()

	if len(readOnly) != len(catalog) {
		t.Fatalf("ReadOnly has %d entries, want %d", len(readOnly), len(catalog))
	}

	for i, entry := range readOnly {
		if !entry.ReadOnly() {
			t.Errorf("entry %d has target %q, want read-only", i+1, entry.Target)
		}

		if entry.Module == nil {
			t.Fatalf("entry %d has no module constructor", i+1)
		}

		if got, want := entry.Module().Name, catalog[i].Module().Name; got != want {
			t.Errorf("entry %d is %q, want %q", i+1, got, want)
		}
	}
}

// TestReadOnly_returnsAFreshSlice proves the read-only view does not share
// storage with Catalog or with a later caller, so an app can append entries.
func TestReadOnly_returnsAFreshSlice(t *testing.T) {
	first := framework.ReadOnly()
	first[0] = gen.Entry{Target: "leaked/lua/leaked.d.tl"}

	second := framework.ReadOnly()
	if !second[0].ReadOnly() || second[0].Module == nil {
		t.Fatalf("ReadOnly shares its backing array between calls: %+v", second[0])
	}

	if target := framework.Catalog()[0].Target; target == "" {
		t.Fatal("ReadOnly cleared a Catalog target in place")
	}
}

// TestLuaCommand_writesTheCatalogueAtTheFrameworkPaths renders the real
// framework catalogue through the library command and checks that each stub
// lands at its declared target, under a caller-supplied output root.
func TestLuaCommand_writesTheCatalogueAtTheFrameworkPaths(t *testing.T) {
	root := t.TempDir()
	entries := framework.Catalog()

	cmd := gen.New(gen.Options{Lua: gen.LuaOptions{Entries: entries, OutDir: root}})
	cmd.SetArgs([]string{"lua"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("gen lua: %v", err)
	}

	for _, entry := range entries {
		module := entry.Module()

		data, err := os.ReadFile(filepath.Join(root, entry.Target)) //nolint:gosec // G304: path is under t.TempDir()
		if err != nil {
			t.Fatalf("read generated %s stub: %v", module.Name, err)
		}

		want, err := gen.RenderStub(module)
		if err != nil {
			t.Fatalf("RenderStub %s: %v", module.Name, err)
		}

		if string(data) != want {
			t.Errorf("%s stub at %s does not match its descriptor", module.Name, entry.Target)
		}
	}
}

// TestTypeStubs_matchTheirDescriptors is the in-process half of the lua-check
// drift gate: every committed stub on disk is exactly what its descriptor
// renders. The test reads the files at their catalogue targets, so it also
// proves the targets point at the real committed artifacts.
func TestTypeStubs_matchTheirDescriptors(t *testing.T) {
	repoRoot := filepath.Join("..", "..")

	for _, entry := range framework.Catalog() {
		module := entry.Module()

		committed, err := os.ReadFile(filepath.Join(repoRoot, entry.Target)) //nolint:gosec // G304: path is a checked-in repo file from the framework catalogue
		if err != nil {
			t.Fatalf("read %s: %v", entry.Target, err)
		}

		got, err := gen.RenderStub(module)
		if err != nil {
			t.Fatalf("RenderStub %s: %v", module.Name, err)
		}

		if string(committed) != got {
			t.Errorf("%s is stale: run 'just lua' and commit the regenerated stub", entry.Target)
		}
	}
}
