package command_test

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/app/command"
)

// chdir switches the process into dir for the duration of the test,
// restoring the original working directory on cleanup. Command-plugin
// discovery is relative to cwd, so exercising it end-to-end means
// running from a directory that actually has a .hex/command tree.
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

func TestRoot_loadsCommandPlugins(t *testing.T) {
	dir := t.TempDir()
	pluginDir := filepath.Join(dir, ".hex", "command", "hello")

	if err := os.MkdirAll(pluginDir, 0o750); err != nil {
		t.Fatal(err)
	}

	config := `
use   = "hello"
short = "say hello"

[flags]
out = { type = "string", usage = "output path", value = "" }
`
	if err := os.WriteFile(filepath.Join(pluginDir, "config.toml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	script := `
local disk = require("disk")
disk.write(cmd.flags().get_string("out"), "hello from plugin")
`
	if err := os.WriteFile(filepath.Join(pluginDir, "run.lua"), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}

	chdir(t, dir)

	out := filepath.Join(dir, "out.txt")

	root := command.Root(hex.New())
	root.SetArgs([]string{"hello", "--out", out})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	got, err := os.ReadFile(out) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}

	if want := "hello from plugin"; string(got) != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

// TestRoot_noHexDirIsNoop proves a missing .hex/command directory does not
// add a plugin section to the command surface — the help output carries no
// "Plugins:" group and the tree still builds and runs.
func TestRoot_noHexDirIsNoop(t *testing.T) {
	chdir(t, t.TempDir())

	root := command.Root(hex.New())

	var out strings.Builder

	root.SetOut(&out)
	root.SetErr(io.Discard)
	root.SetArgs([]string{"--help"})

	if err := root.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}

	if strings.Contains(out.String(), "Plugins:") {
		t.Errorf("plugins group present despite no .hex/command dir:\n%s", out.String())
	}
}
