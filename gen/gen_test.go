package gen_test

import (
	"bytes"
	"embed"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/lua"
)

//go:embed testdata/app.*.md
var appPages embed.FS

// text wraps an in-memory markdown block as a lazy gen.Text source.
func text(s string) gen.Text {
	return func() ([]byte, error) { return []byte(s), nil }
}

// widgetModule builds one descriptor for the generic app catalogue: a module
// field, a documented function with an optional parameter, and an auxiliary
// record its sibling function references.
func widgetModule() *lua.Module {
	m := lua.NewModule("widget")
	m.StubDoc = "Type stub for the `widget` Lua module installed by acme/widget/provider."

	return m.
		Field("version", "string", "1.0.0").
		Func("create", noop,
			lua.Doc("Create a widget.\n\nReturns `(id, err)`: the new id, or `(nil, message)` when the store fails."),
			lua.Params(lua.Required("name", "string"), lua.Optional("size", "integer")),
			lua.Returns("integer", "string"),
		).
		Record("widget_row", "One row of the widget listing.",
			lua.RecordField{Name: "id", Type: "integer"},
			lua.RecordField{Name: "name", Type: "string"},
		).
		Func("list", noop, lua.Params(), lua.Returns("{widget_row}", "string"))
}

// auditModule builds a second descriptor, declared before widget in module-name
// order but after it in the catalogue, so ordering is testable.
func auditModule() *lua.Module {
	m := lua.NewModule("audit")
	m.StubDoc = "Type stub for the `audit` Lua module installed by acme/audit/provider."

	return m.Func("record", noop,
		lua.Doc("Record an audit event."),
		lua.Params(lua.Required("message", "string")),
		lua.Variadic("string"),
		lua.Returns("boolean", "string"),
	)
}

// appCatalog is a consumer app's catalogue: no framework entry, explicit
// targets, and an order that does not match require-name order.
func appCatalog() []gen.Entry {
	return []gen.Entry{
		{Module: widgetModule, Target: "widget/lua/widget.d.tl"},
		{Module: auditModule, Target: "audit/lua/audit.d.tl"},
	}
}

// appRoot is a consumer app's command tree: one visible command with a flag
// and an example, a hidden child under it, and a hidden sibling group.
func appRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "acme",
		Short: "Widget management CLI",
		Long:  "acme manages widgets.",
	}

	serve := &cobra.Command{
		Use:     "serve",
		Short:   "Serve widgets",
		Long:    "Serve widgets over HTTP.",
		Example: "acme serve --addr :8080",
	}
	serve.Flags().String("addr", ":8080", "listen address")
	serve.Flags().Bool("dev", false, "disable caching")
	serve.AddCommand(&cobra.Command{Use: "secret", Short: "Internal serve mode", Hidden: true})

	root.AddCommand(serve, &cobra.Command{Use: "internal", Short: "Internal tooling", Hidden: true})

	return root
}

// appOptions wires the generic app's generators. hidden controls whether the
// `gen` group is mounted hidden (the hex CLI) or visible (a consumer app).
func appOptions(t *testing.T, hidden bool) gen.Options {
	t.Helper()

	return gen.Options{
		Hidden: hidden,
		Root:   appRoot(),
		Man: gen.ManOptions{
			Name:    "acme",
			Section: 1,
			Intro: text(`---
title: acme
section: 1
header: acme manual
footer: acme
---

# NAME

acme - widget management CLI
`),
			Footer: text("# SEE ALSO\n\n**acme**(3) for the scripting API.\n"),
			Lua: &gen.LuaManOptions{
				Section: 3,
				Intro: text(`---
title: acme
section: 3
header: acme manual
footer: acme
---

# NAME

acme - embedded Lua API
`),
				Footer: text("# SEE ALSO\n\n**acme**(1)\n"),
			},
			OutDir: t.TempDir(),
		},
		Lua: gen.LuaOptions{
			Entries: appCatalog(),
			OutDir:  t.TempDir(),
		},
	}
}

// run executes the gen group with args, the way a mounted command runs.
func run(t *testing.T, group *cobra.Command, args ...string) {
	t.Helper()

	group.SetArgs(args)
	group.SetOut(&bytes.Buffer{})

	if err := group.Execute(); err != nil {
		t.Fatalf("gen %s: %v", strings.Join(args, " "), err)
	}
}

func TestNew_rendersAnAppManpageAndTealStubs(t *testing.T) {
	o := appOptions(t, false)
	group := gen.New(o)

	run(t, group, "man")

	for page, golden := range map[string]string{"acme.1.md": "testdata/app.1.md", "acme.3.md": "testdata/app.3.md"} {
		got, err := os.ReadFile(filepath.Join(o.Man.OutDir, page)) //nolint:gosec // G304: path is under t.TempDir()
		if err != nil {
			t.Fatalf("read generated %s: %v", page, err)
		}

		want, err := appPages.ReadFile(golden)
		if err != nil {
			t.Fatalf("read golden for %s: %v", page, err)
		}

		if !bytes.Equal(got, want) {
			t.Errorf("generated %s:\n%s\nwant:\n%s", page, got, want)
		}
	}

	run(t, group, "lua")

	for _, entry := range o.Lua.Entries {
		module := entry.Module()

		got, err := os.ReadFile(filepath.Join(o.Lua.OutDir, entry.Target)) //nolint:gosec // G304: path is under t.TempDir()
		if err != nil {
			t.Fatalf("read generated %s stub: %v", entry.Target, err)
		}

		want, err := gen.RenderStub(module)
		if err != nil {
			t.Fatalf("RenderStub %s: %v", module.Name, err)
		}

		if string(got) != want {
			t.Errorf("generated %s stub:\n%s\nwant:\n%s", entry.Target, got, want)
		}
	}
}

func TestNew_hiddenAndVisibleGroups(t *testing.T) {
	tests := []struct {
		name        string
		hidden      bool
		wantSection bool
	}{
		{name: "visible consumer app", hidden: false, wantSection: true},
		{name: "hidden hex CLI", hidden: true, wantSection: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o := appOptions(t, tt.hidden)
			group := gen.New(o)

			assertGroupVisibility(t, group, tt.hidden)
			assertGenSection(t, o, group, tt.wantSection)
		})
	}
}

// assertGroupVisibility checks that the `gen` group and both subcommands carry
// the requested visibility.
func assertGroupVisibility(t *testing.T, group *cobra.Command, hidden bool) {
	t.Helper()

	if group.Name() != "gen" {
		t.Fatalf("Name() = %q, want gen", group.Name())
	}

	if group.Hidden != hidden {
		t.Errorf("gen.Hidden = %v, want %v", group.Hidden, hidden)
	}

	for _, name := range []string{"man", "lua"} {
		sub, _, err := group.Find([]string{name})
		if err != nil {
			t.Fatalf("find gen %s: %v", name, err)
		}

		if sub.Hidden != hidden {
			t.Errorf("gen %s.Hidden = %v, want %v", name, sub.Hidden, hidden)
		}
	}
}

// assertGenSection checks whether mounting the group on the app tree
// documents it in the generated manpage.
func assertGenSection(t *testing.T, o gen.Options, group *cobra.Command, want bool) {
	t.Helper()

	root := appRoot()
	root.AddCommand(group)

	page, err := gen.RenderManpage(root, o.Man.Intro, o.Man.Footer)
	if err != nil {
		t.Fatalf("RenderManpage: %v", err)
	}

	for _, section := range []string{"## acme gen", "## acme gen lua"} {
		if got := strings.Contains(page, section); got != want {
			t.Errorf("manpage contains %q = %v, want %v", section, got, want)
		}
	}
}

func TestManCommand_usesNameAndSectionForFileNames(t *testing.T) {
	o := appOptions(t, false)
	o.Man.Name = "widgetctl"
	o.Man.Section = 2
	o.Man.Lua.Section = 3

	run(t, gen.New(o), "man")

	for _, page := range []string{"widgetctl.2.md", "widgetctl.3.md"} {
		if _, err := os.Stat(filepath.Join(o.Man.OutDir, page)); err != nil {
			t.Errorf("missing %s: %v", page, err)
		}
	}
}

func TestManCommand_omitsTheLuaPageWhenNotConfigured(t *testing.T) {
	o := appOptions(t, false)
	o.Man.Lua = nil

	run(t, gen.New(o), "man")

	if _, err := os.Stat(filepath.Join(o.Man.OutDir, "acme.1.md")); err != nil {
		t.Fatalf("missing acme.1.md: %v", err)
	}

	if _, err := os.Stat(filepath.Join(o.Man.OutDir, "acme.3.md")); !os.IsNotExist(err) {
		t.Errorf("acme.3.md exists without Lua options (stat err = %v)", err)
	}
}

func TestLuaCommand_rejectsTargetsOutsideTheOutputRoot(t *testing.T) {
	tests := map[string]string{
		"absolute":    filepath.Join(string(filepath.Separator), "tmp", "widget.d.tl"),
		"parent":      "../widget.d.tl",
		"nested up":   "widget/../../widget.d.tl",
		"current dir": ".",
	}

	for name, target := range tests {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			o := gen.Options{
				Lua: gen.LuaOptions{
					Entries: []gen.Entry{{Module: widgetModule, Target: target}},
					OutDir:  root,
				},
			}

			group := gen.New(o)
			group.SetArgs([]string{"lua"})
			group.SetOut(&bytes.Buffer{})

			if err := group.Execute(); err == nil {
				t.Fatalf("gen lua accepted target %q", target)
			}
		})
	}
}

func TestLuaCommand_rejectsIncompleteEntries(t *testing.T) {
	tests := map[string]gen.Entry{
		"no constructor": {Target: "widget/lua/widget.d.tl"},
		"nil module":     {Module: func() *lua.Module { return nil }, Target: "widget/lua/widget.d.tl"},
	}

	for name, entry := range tests {
		t.Run(name, func(t *testing.T) {
			o := gen.Options{Lua: gen.LuaOptions{Entries: []gen.Entry{entry}, OutDir: t.TempDir()}}

			group := gen.New(o)
			group.SetArgs([]string{"lua"})
			group.SetOut(&bytes.Buffer{})

			if err := group.Execute(); err == nil {
				t.Error("gen lua accepted an incomplete catalogue entry")
			}
		})
	}
}

func TestRenderManpage_requiresAnIntro(t *testing.T) {
	if _, err := gen.RenderManpage(appRoot(), nil, nil); err == nil {
		t.Error("RenderManpage rendered a page with no intro")
	}

	if _, err := gen.RenderLuaManpage(appCatalog(), nil, nil); err == nil {
		t.Error("RenderLuaManpage rendered a page with no intro")
	}
}

func TestRenderLuaManpage_isIndependentOfCatalogueOrder(t *testing.T) {
	intro := text("# NAME\n\nacme - embedded Lua API\n")

	forward, err := gen.RenderLuaManpage(appCatalog(), intro, nil)
	if err != nil {
		t.Fatalf("RenderLuaManpage: %v", err)
	}

	entries := appCatalog()
	for i, j := 0, len(entries)-1; i < j; i, j = i+1, j-1 {
		entries[i], entries[j] = entries[j], entries[i]
	}

	reverse, err := gen.RenderLuaManpage(entries, intro, nil)
	if err != nil {
		t.Fatalf("RenderLuaManpage reversed: %v", err)
	}

	if forward != reverse {
		t.Errorf("Lua manpage depends on catalogue order:\nforward:\n%s\nreverse:\n%s", forward, reverse)
	}
}

func TestRenderManpage_rejectsANilRoot(t *testing.T) {
	if _, err := gen.RenderManpage(nil, text("intro"), nil); err == nil {
		t.Error("RenderManpage accepted a nil root")
	}
}

func TestManCommand_defaultsToTheRootCommandName(t *testing.T) {
	o := appOptions(t, false)
	o.Man.Name = ""

	run(t, gen.New(o), "man")

	if _, err := os.Stat(filepath.Join(o.Man.OutDir, "acme.1.md")); err != nil {
		t.Errorf("page not named after the root command: %v", err)
	}
}

func TestManCommand_requiresARootCommand(t *testing.T) {
	o := appOptions(t, false)
	o.Root = nil

	group := gen.New(o)
	group.SetArgs([]string{"man"})
	group.SetOut(&bytes.Buffer{})

	if err := group.Execute(); err == nil {
		t.Error("gen man rendered without a root command")
	}
}

func TestCommands_honourTheOutFlag(t *testing.T) {
	o := appOptions(t, false)
	out := t.TempDir()

	run(t, gen.New(o), "man", "--out", out)
	run(t, gen.New(o), "lua", "--out", out)

	for _, page := range []string{"acme.1.md", "acme.3.md", "widget/lua/widget.d.tl"} {
		if _, err := os.Stat(filepath.Join(out, page)); err != nil {
			t.Errorf("--out target missing %s: %v", page, err)
		}
	}

	if _, err := os.Stat(filepath.Join(o.Man.OutDir, "acme.1.md")); !os.IsNotExist(err) {
		t.Errorf("--out did not override ManOptions.OutDir (stat err = %v)", err)
	}

	if _, err := os.Stat(filepath.Join(o.Lua.OutDir, "widget/lua/widget.d.tl")); !os.IsNotExist(err) {
		t.Errorf("--out did not override LuaOptions.OutDir (stat err = %v)", err)
	}
}

func TestEntry_isReadOnlyWithoutATarget(t *testing.T) {
	if !(gen.Entry{Module: widgetModule}).ReadOnly() {
		t.Error("an entry with no target is not read-only")
	}

	if (gen.Entry{Module: widgetModule, Target: "widget/lua/widget.d.tl"}).ReadOnly() {
		t.Error("an entry with a target is read-only")
	}
}

// TestLuaCommand_skipsReadOnlyEntries proves a target-less catalogue entry is
// documented but never written: `gen lua` neither derives a path for it nor
// constructs its descriptor, so an application catalogue can reference
// framework modules — whose stubs are embedded in their hex packages — without
// regenerating them.
func TestLuaCommand_skipsReadOnlyEntries(t *testing.T) {
	root := t.TempDir()
	entries := []gen.Entry{
		{Module: auditModule},
		{Module: nil}, // skipped before describe: a read-only entry may be bare
		{Module: widgetModule, Target: "widget/lua/widget.d.tl"},
	}

	group := gen.New(gen.Options{Lua: gen.LuaOptions{Entries: entries, OutDir: root}})

	var out bytes.Buffer

	group.SetArgs([]string{"lua"})
	group.SetOut(&out)

	if err := group.Execute(); err != nil {
		t.Fatalf("gen lua: %v", err)
	}

	written := tree(t, root)
	if want := []string{"widget/lua/widget.d.tl"}; !slices.Equal(written, want) {
		t.Errorf("gen lua wrote %v, want %v", written, want)
	}

	if !strings.Contains(out.String(), "widget/lua/widget.d.tl") {
		t.Errorf("report does not name the written stub:\n%s", out.String())
	}

	if strings.Contains(out.String(), "audit") {
		t.Errorf("report names a read-only entry:\n%s", out.String())
	}
}

// TestRenderLuaManpage_includesReadOnlyEntries proves a target-less entry still
// contributes its descriptor to the Lua reference page, so an application
// catalogue documents the framework's modules it never writes.
func TestRenderLuaManpage_includesReadOnlyEntries(t *testing.T) {
	page, err := gen.RenderLuaManpage(
		[]gen.Entry{{Module: auditModule}, {Module: widgetModule}},
		text("# NAME\n\nacme - embedded Lua API\n"),
		nil,
	)
	if err != nil {
		t.Fatalf("RenderLuaManpage: %v", err)
	}

	for _, want := range []string{"## audit", "## widget", "widget.create"} {
		if !strings.Contains(page, want) {
			t.Errorf("Lua manpage is missing %q:\n%s", want, page)
		}
	}
}

// TestNew_luaOnlyMountsOnlyTheLuaCommand proves an application can mount the
// generator without a manpage intro or page name: only the visible `lua`
// subcommand exists, and it writes the catalogue.
func TestNew_luaOnlyMountsOnlyTheLuaCommand(t *testing.T) {
	o := gen.Options{
		LuaOnly: true,
		Lua:     gen.LuaOptions{Entries: appCatalog(), OutDir: t.TempDir()},
	}
	group := gen.New(o)

	if group.Hidden {
		t.Error("the lua-only group is hidden; an application mounts it visible")
	}

	if !strings.Contains(group.Short, "Lua") {
		t.Errorf("group Short = %q, want a Lua-facing description", group.Short)
	}

	if findChild(group, "man") != nil {
		t.Error("the lua-only group mounts gen man")
	}

	sub := findChild(group, "lua")
	if sub == nil {
		t.Fatal("the lua-only group has no lua subcommand")
	}

	if sub.Hidden {
		t.Error("gen lua is hidden; an application mounts it visible")
	}

	run(t, group, "lua")

	for _, entry := range o.Lua.Entries {
		if _, err := os.Stat(filepath.Join(o.Lua.OutDir, entry.Target)); err != nil { //nolint:gosec // G304: path is under t.TempDir()
			t.Errorf("lua-only mount did not write %s: %v", entry.Target, err)
		}
	}
}

func TestLuaCommand_withAnEmptyCatalogueWritesNothing(t *testing.T) {
	root := t.TempDir()

	run(t, gen.New(gen.Options{Lua: gen.LuaOptions{OutDir: root}}), "lua")

	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read output root: %v", err)
	}

	if len(entries) != 0 {
		t.Errorf("gen lua with an empty catalogue wrote %d entries", len(entries))
	}
}

// findChild returns cmd's direct subcommand named name, or nil.
func findChild(cmd *cobra.Command, name string) *cobra.Command {
	for _, c := range cmd.Commands() {
		if c.Name() == name {
			return c
		}
	}

	return nil
}

// tree lists the slash-separated paths of every file under root, sorted, so a
// test can assert exactly which stubs a run wrote.
func tree(t *testing.T, root string) []string {
	t.Helper()

	var files []string

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() {
			return nil
		}

		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}

		files = append(files, filepath.ToSlash(rel))

		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}

	slices.Sort(files)

	return files
}
