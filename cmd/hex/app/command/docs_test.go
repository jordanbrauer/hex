package command_test

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/app/command"
)

// repoRoot is the repository root, relative to this package's directory.
const repoRoot = "../../../.."

// root builds hex's real command tree, the way the binary does.
func root(t *testing.T) *cobra.Command {
	t.Helper()

	return command.Root(hex.New())
}

// child returns cmd's direct subcommand with the given name, or nil.
func child(cmd *cobra.Command, name string) *cobra.Command {
	for _, c := range cmd.Commands() {
		if c.Name() == name {
			return c
		}
	}

	return nil
}

// TestRoot_mountsGenAsAHiddenGroup pins the TASK-119 rename: `gen-man` and
// `gen-lua` are gone with no alias, replaced by a hidden `gen` group with `man`
// and `lua` subcommands.
func TestRoot_mountsGenAsAHiddenGroup(t *testing.T) {
	tree := root(t)

	group := child(tree, "gen")
	if group == nil {
		t.Fatal("hex has no `gen` command")
	}

	if !group.Hidden {
		t.Error("`gen` is visible; the hex CLI mounts it hidden")
	}

	for _, name := range []string{"man", "lua"} {
		sub := child(group, name)
		if sub == nil {
			t.Fatalf("`gen` has no %q subcommand", name)
		}

		if !sub.Hidden {
			t.Errorf("`gen %s` is visible; the hex CLI mounts it hidden", name)
		}
	}

	for _, retired := range retiredCommands {
		if child(tree, retired) != nil {
			t.Errorf("hex still mounts the retired `%s` command", retired)
		}
	}
}

// TestGenMan_regeneratesTheCommittedManpages is the byte-parity guard for the
// generator refactor: the mounted `hex gen man` command, with the hex CLI's own
// name, section, intros, footers, and catalogue, reproduces docs/man/hex.1.md
// and docs/man/hex.3.md exactly.
func TestGenMan_regeneratesTheCommittedManpages(t *testing.T) {
	out := t.TempDir()

	tree := root(t)
	tree.SetArgs([]string{"gen", "man", "--out", out})
	tree.SetOut(io.Discard)
	tree.SetErr(io.Discard)

	if err := tree.Execute(); err != nil {
		t.Fatalf("hex gen man: %v", err)
	}

	for _, page := range []string{"hex.1.md", "hex.3.md"} {
		got, err := os.ReadFile(filepath.Join(out, page)) //nolint:gosec // G304: path is under t.TempDir()
		if err != nil {
			t.Fatalf("read generated %s: %v", page, err)
		}

		want, err := os.ReadFile(filepath.Join(repoRoot, "docs", "man", page)) //nolint:gosec // G304: path is a checked-in repo file
		if err != nil {
			t.Fatalf("read committed %s: %v", page, err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("generated %s does not match docs/man/%s:\n%s", page, page, got)
		}
	}
}

// TestGenMan_keepsHiddenCommandsOutOfTheReference proves the hidden `gen`
// group does not leak into hex(1), matching the old hidden gen-man/gen-lua
// behaviour.
func TestGenMan_keepsHiddenCommandsOutOfTheReference(t *testing.T) {
	page, err := os.ReadFile(filepath.Join(repoRoot, "docs", "man", "hex.1.md")) //nolint:gosec // G304: path is a checked-in repo file
	if err != nil {
		t.Fatalf("read hex.1.md: %v", err)
	}

	for _, want := range []string{
		"# COMMANDS", "# SEE ALSO",
		"## hex init", "## hex make provider", "## hex make controller",
	} {
		if !bytes.Contains(page, []byte(want)) {
			t.Errorf("hex.1 markdown missing %q", want)
		}
	}

	for _, unwanted := range []string{"## hex gen", "gen-man", "gen-lua"} {
		if bytes.Contains(page, []byte(unwanted)) {
			t.Errorf("hex.1 markdown contains %q", unwanted)
		}
	}
}
