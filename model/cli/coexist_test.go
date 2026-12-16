package modelcli_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/lua/plugin"
	"github.com/jordanbrauer/hex/model"
	modelcli "github.com/jordanbrauer/hex/model/cli"
	"github.com/jordanbrauer/hex/model/provider"
)

func chdir(t *testing.T, dir string) {
	t.Helper()

	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chdir(cwd) })

	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
}

func writeFixturePlugin(t *testing.T, dir string) {
	t.Helper()

	pluginDir := filepath.Join(dir, ".hex", "command", "hello")
	if err := os.MkdirAll(pluginDir, 0o750); err != nil {
		t.Fatalf("mkdir plugin dir: %v", err)
	}

	files := map[string]string{
		"config.toml": fixtureString(t, "plugin/hello/config.toml"),
		"run.lua":     fixtureString(t, "plugin/hello/run.lua"),
	}

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(pluginDir, name), []byte(content), 0o600); err != nil {
			t.Fatalf("write plugin %s: %v", name, err)
		}
	}
}

func newTestRoot() *cobra.Command {
	return &cobra.Command{
		Use:           "app",
		SilenceErrors: true,
		SilenceUsage:  true,
	}
}

func executeRoot(t *testing.T, root *cobra.Command, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs(args)

	err := root.Execute()

	return out.String(), err
}

func TestAdapter_coexistsWithManualCobraCommandsAndLuaPlugins(t *testing.T) {
	dir := t.TempDir()
	writeFixturePlugin(t, dir)
	chdir(t, dir)

	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()
	catalog := newWidgetCatalog(t, repo)

	root := newTestRoot()
	manual := &cobra.Command{
		Use: "manual",
		RunE: func(cmd *cobra.Command, _ []string) error {
			_, err := fmt.Fprintln(cmd.OutOrStdout(), "manual ran")

			return err
		},
	}
	root.AddCommand(manual)

	if err := modelcli.Mount(root, catalog, modelcli.Options{}); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	exec := plugin.NewRuntimeExecutor()
	if err := plugin.LoadInto(root, plugin.Group{ID: "plugins", Title: "Plugins:"}, []string{".hex/command"}, exec); err != nil {
		t.Fatalf("LoadInto: %v", err)
	}

	assertManualCommand(t, root)
	assertModelCommand(t, root)
	assertPluginCommand(t, root, dir)
}

func assertManualCommand(t *testing.T, root *cobra.Command) {
	t.Helper()

	stdout, err := executeRoot(t, root, "manual")
	if err != nil {
		t.Fatalf("manual command: %v", err)
	}

	if strings.TrimSpace(stdout) != "manual ran" {
		t.Errorf("manual output = %q, want manual ran", stdout)
	}
}

func assertModelCommand(t *testing.T, root *cobra.Command) {
	t.Helper()

	stdout, err := executeRoot(t, root, "widgets", "show", "w1")
	if err != nil {
		t.Fatalf("model command: %v", err)
	}

	assertJSONFixture(t, stdout, "outputs/show.json")
}

func assertPluginCommand(t *testing.T, root *cobra.Command, dir string) {
	t.Helper()

	outPath := filepath.Join(dir, "plugin-out.txt")

	if _, err := executeRoot(t, root, "hello", "--out", outPath); err != nil {
		t.Fatalf("plugin command: %v", err)
	}

	data, err := os.ReadFile(outPath) //nolint:gosec // G304: path is built by the test inside its temp dir
	if err != nil {
		t.Fatalf("read plugin output: %v", err)
	}

	if string(data) != "hello from plugin" {
		t.Errorf("plugin output = %q, want hello from plugin", string(data))
	}
}

func TestAdapter_mountRefusesToReplaceExistingCommands(t *testing.T) {
	repo := newWidgetRepo()
	catalog := newFullCatalog(t, repo)
	adapter := newAdapter(t, catalog, modelcli.Options{})

	root := newTestRoot()
	existing := &cobra.Command{Use: "widgets", Run: func(*cobra.Command, []string) {}}
	root.AddCommand(existing)

	before := len(root.Commands())

	err := adapter.Mount(root)
	if err == nil || !strings.Contains(err.Error(), "already registered") {
		t.Fatalf("Mount error = %v, want already registered", err)
	}

	if len(root.Commands()) != before {
		t.Errorf("root commands = %d, want %d after failed Mount", len(root.Commands()), before)
	}

	if got, _, findErr := root.Find([]string{"widgets"}); findErr != nil || got != existing {
		t.Error("existing widgets command was replaced")
	}

	if _, ok := adapter.Group("Customer"); !ok {
		t.Error("adapter state damaged after failed Mount")
	}
}

func TestMount_rejectsNilAdapterOrRoot(t *testing.T) {
	var adapter *modelcli.Adapter

	if err := adapter.Mount(newTestRoot()); err == nil {
		t.Error("nil adapter Mount did not fail")
	}

	catalog := newFullCatalog(t, newWidgetRepo())
	if err := newAdapter(t, catalog, modelcli.Options{}).Mount(nil); err == nil {
		t.Error("nil root Mount did not fail")
	}
}

func TestMount_wiresCatalogResolvedFromModelProviderContainer(t *testing.T) {
	repo := newWidgetRepo()
	repo.records["w1"] = seededWidget()

	kernel := hex.New()
	models := &provider.Provider{
		Models: []model.Definition{
			model.Define[Widget](model.WithRepository(repo)),
		},
	}

	if err := kernel.Register(models); err != nil {
		t.Fatalf("Register: %v", err)
	}

	if err := kernel.Bootstrap(context.Background()); err != nil {
		t.Fatalf("Bootstrap: %v", err)
	}

	raw, err := kernel.Make("models")
	if err != nil {
		t.Fatalf("Make(models): %v", err)
	}

	catalog, ok := raw.(*model.Catalog)
	if !ok {
		t.Fatalf("models binding = %T, want *model.Catalog", raw)
	}

	root := newTestRoot()
	if err := modelcli.Mount(root, catalog, modelcli.Options{}); err != nil {
		t.Fatalf("Mount: %v", err)
	}

	stdout, err := executeRoot(t, root, "widgets", "show", "w1")
	if err != nil {
		t.Fatalf("show via wired root: %v", err)
	}

	assertJSONFixture(t, stdout, "outputs/show.json")
}
