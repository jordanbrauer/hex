package genman_test

import (
	"embed"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/genman"
)

//go:embed testdata/*.d.tl
var stubs embed.FS

func TestGenMan_skipsCommentLinesInsideRecords(t *testing.T) {
	fixture, err := stubs.ReadFile("testdata/probe.d.tl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	root := t.TempDir()
	target := filepath.Join(root, "probe", "lua", "probe.d.tl")

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		t.Fatalf("mkdir fixture tree: %v", err)
	}

	if err := os.WriteFile(target, fixture, 0o644); err != nil { //nolint:gosec // G306: temporary test fixture, 0644 is intended
		t.Fatalf("write fixture: %v", err)
	}

	out := t.TempDir()

	t.Chdir(root)

	cmd := genman.New(&cobra.Command{Use: "hex"})
	cmd.SetArgs([]string{"--out", out})
	cmd.SetOut(io.Discard)

	if err := cmd.Execute(); err != nil {
		t.Fatalf("gen-man: %v", err)
	}

	data, err := os.ReadFile(filepath.Join(out, "hex.3.md")) //nolint:gosec // G304: path is under t.TempDir()
	if err != nil {
		t.Fatalf("read generated hex.3: %v", err)
	}

	page := string(data)

	// The module section must hold exactly the signatures: the doc prose and
	// LuaDoc tags above them are comments, including the colon-bearing line
	// that a field-shaped parse would split into `--- Returns `(value` and
	// `err)` on either side of the colon, and the `...: any` vararg tail that
	// must survive verbatim.
	wants := []string{
		"`probe.get`\n:   `function(key: string): (string, string)`\n\n",
		"`probe.query`\n:   `function(sql: string, ...: any): ({{string:any}}, string)`\n\n",
	}

	for _, want := range wants {
		if !strings.Contains(page, want) {
			t.Errorf("hex.3 does not render the probe module as signatures only:\n%s", page)
		}
	}

	if got := strings.Count(page, "`probe."); got != 2 {
		t.Errorf("hex.3 has %d probe fields, want exactly two (the get and query signatures):\n%s", got, page)
	}
}
