package make_test

import (
	"bytes"
	"context"
	"fmt"
	"go/format"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/hextest"

	"github.com/jordanbrauer/hex/cmd/hex/app/provider"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

// modulePath is the module the seeded project declares in go.mod.
const modulePath = "example.com/demo"

// newApp builds a booted *hex.App carrying the CLI's own generator provider,
// so the commands under test resolve the real Service from the container
// (generator.Resolve) exactly as `hex make` does.
func newApp(t *testing.T) *hex.App {
	t.Helper()

	return hextest.NewApp(t, provider.Generator())
}

// runCmd executes cmd with args through cobra's real dispatch path and returns
// its stdout. Cobra's own error/usage printing is silenced so tests assert on
// the returned error only.
func runCmd(t *testing.T, cmd *cobra.Command, args ...string) (string, error) {
	t.Helper()

	var out strings.Builder

	cmd.SetOut(&out)
	cmd.SetErr(io.Discard)
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs(args)

	err := cmd.ExecuteContext(context.Background())

	return out.String(), err
}

// seedProject writes a minimal marker-bearing hex project into a fresh temp
// dir and chdirs into it, because generator.ProjectRoot resolves the project
// from the working directory. The tree mirrors what `hex init --web` scaffolds:
// app/boot.go carries // hex:providers, app/provider/routes.go carries
// // hex:routes plus the blank app/controller import `hex make controller`
// promotes, and app/command/root.go carries // hex:commands.
func seedProject(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	writeFiles(t, dir, map[string]string{
		"go.mod": "module " + modulePath + "\n\ngo 1.26\n",
		"app/boot.go": `package app

import (
	"github.com/jordanbrauer/hex"

	"example.com/demo/app/provider"
)

// Boot registers every provider with kernel.
func Boot(kernel *hex.App) error {
	return kernel.Register(
		provider.Config(),
		provider.Log(),
		// hex:providers
	)
}
`,
		"app/provider/routes.go": `package provider

import (
	"github.com/jordanbrauer/hex/container"
	"github.com/jordanbrauer/hex/provider"
	"github.com/jordanbrauer/hex/web"

	_ "example.com/demo/app/controller"
)

// Routes attaches application HTTP routes to the web server.
type Routes struct {
	provider.Base
}

// Register attaches routes to the web.Server registered by the web provider.
func (p *Routes) Register(app provider.Application) error {
	server, err := container.Make[*web.Server](app, "http")
	if err != nil {
		return err
	}

	e := server.Echo()
	_ = e

	// hex:routes

	return nil
}
`,
		"app/command/root.go": `package command

import (
	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
)

// Root builds the application's cobra command tree.
func Root(app *hex.App) *cobra.Command {
	root := &cobra.Command{Use: "demo"}

	commands := []*cobra.Command{
		// hex:commands
	}

	root.AddCommand(commands...)

	return root
}
`,
	})

	t.Chdir(dir)

	return dir
}

// projectlessDir returns a temp dir with no go.mod and chdirs into it, so
// generator.ProjectRoot walks out of the tree without finding a project.
func projectlessDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Chdir(dir)

	if _, _, err := generator.ProjectRoot(); err == nil {
		t.Fatalf("temp dir %s resolves to a Go module; cannot exercise the missing-go.mod path", dir)
	}

	return dir
}

// writeFiles writes rel-name -> body under dir, creating parent dirs.
func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()

	for name, body := range files {
		path := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatalf("mkdir for %s: %v", name, err)
		}

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

// appendFile appends body to path, simulating a developer edit that a later
// unforced generator run must not clobber.
func appendFile(t *testing.T, path, body string) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	if _, err := f.WriteString(body); err != nil {
		t.Fatalf("append %s: %v", path, err)
	}

	if err := f.Close(); err != nil {
		t.Fatalf("close %s: %v", path, err)
	}
}

// tree snapshots every file under dir (relative path -> contents) so a test
// can prove a failing run left the project byte-for-byte untouched.
func tree(t *testing.T, dir string) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}

		data, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			return err
		}

		files[rel] = string(data)

		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", dir, err)
	}

	return files
}

// assertTreeUnchanged proves an errored command wrote nothing at all.
func assertTreeUnchanged(t *testing.T, dir string, before map[string]string) {
	t.Helper()

	after := tree(t, dir)
	if !maps.Equal(before, after) {
		t.Errorf("project tree changed on error:\nbefore: %v\nafter:  %v", slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// assertCreated proves exactly want files were created by the run. Files that
// existed before may have been wired in place (marker registrations), so this
// helper says nothing about them.
func assertCreated(t *testing.T, dir string, before map[string]string, want ...string) {
	t.Helper()

	added := make([]string, 0, len(before))

	for name := range tree(t, dir) {
		if _, seeded := before[name]; !seeded {
			added = append(added, name)
		}
	}

	sort.Strings(added)

	want = slices.Clone(want)
	sort.Strings(want)

	if !slices.Equal(added, want) {
		t.Errorf("created files = %v, want %v", added, want)
	}
}

// assertAdded proves exactly want files were created and no pre-existing file
// was rewritten, for generators that do not wire existing files.
func assertAdded(t *testing.T, dir string, before map[string]string, want ...string) {
	t.Helper()

	after := tree(t, dir)

	for name, body := range before {
		if after[name] != body {
			t.Errorf("pre-existing file %s was rewritten", name)
		}
	}

	added := make([]string, 0, len(after))

	for name := range after {
		if _, seeded := before[name]; !seeded {
			added = append(added, name)
		}
	}

	sort.Strings(added)

	want = slices.Clone(want)
	sort.Strings(want)

	if !slices.Equal(added, want) {
		t.Errorf("created files = %v, want %v", added, want)
	}
}

// mustRead returns rel's contents, failing the test when it is absent.
func mustRead(t *testing.T, dir, rel string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}

	return string(data)
}

// mustContain asserts src contains every want string.
func mustContain(t *testing.T, label, src string, want ...string) {
	t.Helper()

	for _, w := range want {
		if !strings.Contains(src, w) {
			t.Errorf("%s missing %q:\n%s", label, w, src)
		}
	}
}

// mustNotContain asserts src contains none of the unwanted strings.
func mustNotContain(t *testing.T, label, src string, unwanted ...string) {
	t.Helper()

	for _, w := range unwanted {
		if strings.Contains(src, w) {
			t.Errorf("%s unexpectedly contains %q:\n%s", label, w, src)
		}
	}
}

// mustWireAbove asserts insertion lands on a line strictly before the marker
// line, i.e. the generator wired its registration above the marker rather than
// below it or not at all. Marker detection mirrors generator.markerLineIndex:
// the marker must be the whole line once trimmed, so doc-comment prose that
// mentions a marker in the same file does not count.
func mustWireAbove(t *testing.T, label, src, insertion, marker string) {
	t.Helper()

	insertAt, markerAt := -1, -1

	for i, line := range strings.Split(src, "\n") {
		if insertAt < 0 && strings.Contains(line, insertion) {
			insertAt = i
		}

		if markerAt < 0 && strings.TrimSpace(line) == marker {
			markerAt = i
		}
	}

	if insertAt < 0 {
		t.Fatalf("%s missing wiring %q:\n%s", label, insertion, src)
	}

	if markerAt < 0 {
		t.Fatalf("%s missing marker %q:\n%s", label, marker, src)
	}

	if insertAt > markerAt {
		t.Errorf("%s wired %q below %q:\n%s", label, insertion, marker, src)
	}
}

// mustGlob returns the base names under dir matching pattern, failing when
// there are none.
func mustGlob(t *testing.T, dir, pattern string) []string {
	t.Helper()

	matches, err := filepath.Glob(filepath.Join(dir, pattern))
	if err != nil {
		t.Fatalf("glob %s: %v", pattern, err)
	}

	if len(matches) == 0 {
		t.Fatalf("no files match %s under %s", pattern, dir)
	}

	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, filepath.Base(m))
	}

	sort.Strings(names)

	return names
}

// assertGoFormatted proves every .go file under dir is gofmt-formatted — the
// guarantee a scaffolded project's own `just fmt-check` gate relies on.
func assertGoFormatted(t *testing.T, dir string) {
	t.Helper()

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || filepath.Ext(path) != ".go" {
			return nil
		}

		src, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			return err
		}

		formatted, err := format.Source(src)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}

		if !bytes.Equal(src, formatted) {
			rel, _ := filepath.Rel(dir, path)
			t.Errorf("%s is not gofmt-formatted", rel)
		}

		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
}
