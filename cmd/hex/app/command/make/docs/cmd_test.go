package docs_test

import (
	"context"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/docs"
	"github.com/jordanbrauer/hex/cmd/hex/app/provider"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/cmd/hex/infrastructure/embedfs"
	"github.com/jordanbrauer/hex/gen"
	"github.com/jordanbrauer/hex/hextest"
	"github.com/jordanbrauer/hex/site/export"
)

// modulePath is the module the seeded project declares in go.mod.
const modulePath = "example.com/demo"

// newService builds a generator service over the embedded template tree.
func newService(t *testing.T) *generator.Service {
	t.Helper()

	return generator.NewService(embedfs.New())
}

// project seeds a minimal hex project: a go.mod for ProjectRoot and the module
// path, a justfile to wire recipes into, and a .gitignore that already ignores
// the shared dist/ tree.
func project(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"go.mod":     "module " + modulePath + "\n\ngo 1.26\n",
		"justfile":   "default:\n    @just --list\n",
		".gitignore": "/dist/\n",
	}

	for name, body := range files {
		path := filepath.Join(dir, name)

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

// data returns the template data a command run resolves for the seeded project.
func data(root string) docs.TemplateData {
	return docs.TemplateDataFor(root, modulePath, "")
}

// generate scaffolds the docs source into root.
func generate(t *testing.T, root string, opts generator.Options) []generator.Action {
	t.Helper()

	actions, err := docs.Generate(context.Background(), newService(t), root, data(root), opts)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}

	return actions
}

// read returns root/rel's contents.
func read(t *testing.T, root, rel string) string {
	t.Helper()

	body, err := os.ReadFile(filepath.Join(root, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir)
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}

	return string(body)
}

// assertPresent fails when any root/rel is missing.
func assertPresent(t *testing.T, root string, rels ...string) {
	t.Helper()

	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(root, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
}

// assertAbsent fails when any root/rel exists.
func assertAbsent(t *testing.T, root string, rels ...string) {
	t.Helper()

	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(root, rel)); err == nil {
			t.Errorf("%s must not exist", rel)
		}
	}
}

// assertContains fails when root/rel is missing any want.
func assertContains(t *testing.T, root, rel string, want ...string) {
	t.Helper()

	body := read(t, root, rel)
	for _, w := range want {
		if !strings.Contains(body, w) {
			t.Errorf("%s missing %q:\n%s", rel, w, body)
		}
	}
}

// assertNotContains fails when root/rel contains any unwanted string.
func assertNotContains(t *testing.T, root, rel string, unwanted ...string) {
	t.Helper()

	body := read(t, root, rel)
	for _, w := range unwanted {
		if strings.Contains(body, w) {
			t.Errorf("%s unexpectedly contains %q", rel, w)
		}
	}
}

// tree snapshots every file under root (relative path -> contents).
func tree(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}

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

		body, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir)
		if err != nil {
			return err
		}

		files[rel] = string(body)

		return nil
	})
	if err != nil {
		t.Fatalf("snapshot %s: %v", root, err)
	}

	return files
}

// runCmd executes cmd through cobra's real dispatch path.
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

// TestGenerate_writesTheDocsSourceLayout proves the command emits the
// collocated docs/wiki shape — content, theme, resources, the Vite config, a
// starter page, and a README — and nothing from hex's own docs tree.
func TestGenerate_writesTheDocsSourceLayout(t *testing.T) {
	root := project(t)

	generate(t, root, generator.Options{})

	assertPresent(t, root,
		"docs/wiki/content/site.toml",
		"docs/wiki/content/start/overview.md",
		"docs/wiki/theme/theme.toml",
		"docs/wiki/theme/templates/index.html",
		"docs/wiki/theme/templates/entry.html",
		"docs/wiki/theme/templates/section.html",
		"docs/wiki/theme/templates/tag.html",
		"docs/wiki/theme/templates/tags.html",
		"docs/wiki/theme/templates/lexicon.html",
		"docs/wiki/theme/templates/search.html",
		"docs/wiki/theme/templates/stats.html",
		"docs/wiki/theme/templates/notfound.html",
		"docs/wiki/theme/templates/partials/header.html",
		"docs/wiki/theme/templates/partials/footer.html",
		"docs/wiki/resources/css/app.css",
		"docs/wiki/resources/js/app.js",
		"docs/wiki/package.json",
		"docs/wiki/vite.config.js",
		"docs/wiki/README.md",
	)

	assertAbsent(t, root,
		"docs/wiki/public",
		"docs/wiki/node_modules",
		"docs/wiki/pnpm-lock.yaml",
		"docs/wiki/theme/assets",
		"docs/wiki/content/reference",
		"docs/wiki/content/guides",
	)

	assertContains(t, root, "docs/wiki/content/site.toml",
		`title = "Demo"`, `theme = "../theme"`, `assets = "../../../dist/wiki/assets"`,
		`name = "start"`,
	)
	assertContains(t, root, "docs/wiki/content/start/overview.md",
		"This is the Demo documentation site.",
	)
	assertContains(t, root, "docs/wiki/README.md",
		".lua", ".tl", ".fnl", "server-side",
	)
	assertContains(t, root, "docs/wiki/package.json",
		`"vite"`, `"build": "vite build"`,
	)
	assertNotContains(t, root, "docs/wiki/package.json",
		"tailwindcss", "alpinejs", "htmx", "flexsearch",
	)
	assertContains(t, root, "docs/wiki/vite.config.js",
		`outDir: "../../dist/wiki/assets"`, "publicDir: false",
	)

	// The theme templates are themselves html/template sources for the site
	// engine. They must land verbatim, not be evaluated as generator
	// templates.
	assertContains(t, root, "docs/wiki/theme/templates/index.html",
		`{{define "index"}}`, "{{.Site.Title}}", "{{range .Sections}}",
	)
}

// TestGenerate_buildsWithGenDocs proves the generated source is a working site
// source: the same site.Build + render path `hex gen docs` runs produces the
// complete artifact, including the starter page. The paths come from gen's
// defaults, so a scaffold that drifts from `hex gen docs`'s default
// docs/wiki/content -> dist/wiki layout fails here.
func TestGenerate_buildsWithGenDocs(t *testing.T) {
	root := project(t)

	generate(t, root, generator.Options{})

	content := filepath.Join(root, gen.DefaultDocsDir)
	out := filepath.Join(root, gen.DefaultDocsOut)

	wantAssets, err := filepath.Rel(content, filepath.Join(out, "assets"))
	if err != nil {
		t.Fatalf("resolve assets path: %v", err)
	}

	assertContains(t, root, filepath.Join(gen.DefaultDocsDir, "site.toml"),
		`assets = "`+filepath.ToSlash(wantAssets)+`"`,
	)

	err = export.Export(context.Background(), export.Options{Dir: content, Out: out})
	if err != nil {
		t.Fatalf("export generated docs source: %v", err)
	}

	for _, rel := range []string{
		"index.html",
		"404.html",
		"start/index.html",
		"start/overview/index.html",
		"tags/index.html",
		"tag/start/index.html",
		"lexicon/index.html",
		"stats/index.html",
		"search/index.html",
		"search-index.json",
		"graph.json",
	} {
		assertPresent(t, root, filepath.Join(gen.DefaultDocsOut, rel))
	}

	index := filepath.Join(gen.DefaultDocsOut, "index.html")
	assertContains(t, root, index, "<title>Demo</title>", "<h1>Demo</h1>")
	assertContains(t, root, filepath.Join(gen.DefaultDocsOut, "start", "overview", "index.html"),
		"This is the Demo documentation site.", "Built with",
	)
}

// TestGenerate_refusesExistingFilesWithoutForce proves an existing docs tree is
// refused before anything is written, so a failed run never leaves a partial
// scaffold.
func TestGenerate_refusesExistingFilesWithoutForce(t *testing.T) {
	root := project(t)

	generate(t, root, generator.Options{})

	before := tree(t, root)

	_, err := docs.Generate(context.Background(), newService(t), root, data(root), generator.Options{})
	if err == nil || !strings.Contains(err.Error(), "refusing to overwrite") {
		t.Fatalf("Generate = %v, want a refusing-to-overwrite error", err)
	}

	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("project tree changed on refusal\nbefore: %v\nafter:  %v",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// TestGenerate_isIdempotentWithForce proves a forced rerun reproduces every
// file byte-for-byte and does not duplicate the justfile recipe block or the
// .gitignore entries.
func TestGenerate_isIdempotentWithForce(t *testing.T) {
	root := project(t)

	generate(t, root, generator.Options{})

	before := tree(t, root)

	generate(t, root, generator.Options{Force: true})

	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("forced rerun changed the tree\nbefore: %v\nafter:  %v",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}

	if got := strings.Count(read(t, root, "justfile"), "# hex:docs recipes"); got != 1 {
		t.Errorf("justfile carries %d docs recipe blocks, want 1", got)
	}

	if got := strings.Count(read(t, root, ".gitignore"), "node_modules/"); got != 1 {
		t.Errorf(".gitignore carries %d node_modules entries, want 1", got)
	}
}

// TestGenerate_wiresTheArtifactWorkflow proves the docs recipes land in an
// existing justfile, existing recipes survive, and the docs outputs are added
// to .gitignore without duplicating a line that is already there.
func TestGenerate_wiresTheArtifactWorkflow(t *testing.T) {
	root := project(t)

	own := "default:\n    @just --list\n\ntest:\n    go test ./...\n"
	ignore := "/dist/\n.env\n"

	if err := os.WriteFile(filepath.Join(root, "justfile"), []byte(own), 0o600); err != nil {
		t.Fatalf("write justfile: %v", err)
	}

	if err := os.WriteFile(filepath.Join(root, ".gitignore"), []byte(ignore), 0o600); err != nil {
		t.Fatalf("write .gitignore: %v", err)
	}

	generate(t, root, generator.Options{})

	justfile := read(t, root, "justfile")
	for _, want := range []string{
		"test:\n    go test ./...",
		"docs-install:", "docs-fe:", "docs-build: docs-fe", "docs-serve:",
		"hex gen docs", "pnpm exec vite build",
	} {
		if !strings.Contains(justfile, want) {
			t.Errorf("justfile missing %q:\n%s", want, justfile)
		}
	}

	gitignore := read(t, root, ".gitignore")
	for _, want := range []string{"/dist/", ".env", "node_modules/", "pnpm-debug.log"} {
		if !strings.Contains(gitignore, want) {
			t.Errorf(".gitignore missing %q:\n%s", want, gitignore)
		}
	}

	if got := strings.Count(gitignore, "/dist/"); got != 1 {
		t.Errorf(".gitignore carries %d /dist/ entries, want 1:\n%s", got, gitignore)
	}
}

// TestGenerate_dryRunWritesNothing proves --dry-run projects the actions —
// including the justfile and .gitignore wiring — without touching the project.
func TestGenerate_dryRunWritesNothing(t *testing.T) {
	root := project(t)

	before := tree(t, root)

	actions := generate(t, root, generator.Options{DryRun: true})

	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("dry run changed the tree\nbefore: %v\nafter:  %v",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}

	kinds := map[string]int{}
	for _, action := range actions {
		kinds[action.Kind]++
	}

	if kinds["create"] == 0 || kinds["wire"] == 0 {
		t.Errorf("dry-run actions = %v, want creates and a justfile/gitignore wire", kinds)
	}
}

// TestGenerate_withoutAJustfileLeavesItAlone proves a project with no justfile
// still gets its docs source and .gitignore, and no justfile is invented.
func TestGenerate_withoutAJustfileLeavesItAlone(t *testing.T) {
	root := t.TempDir()

	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module "+modulePath+"\n"), 0o600); err != nil {
		t.Fatalf("write go.mod: %v", err)
	}

	generate(t, root, generator.Options{})

	assertPresent(t, root, "docs/wiki/package.json", ".gitignore")
	assertAbsent(t, root, "justfile")
}

// TestGenerate_refusesAJustfileRecipeConflict proves a justfile that already
// defines a docs-* recipe is rejected before any file is written, instead of
// gaining a duplicate definition that would make `just` refuse to parse it.
// Quiet and parameterized recipe headers are just as binding as the plain form.
func TestGenerate_refusesAJustfileRecipeConflict(t *testing.T) {
	justfiles := map[string]string{
		"plain":           "default:\n    @just --list\n\ndocs-build:\n    echo mine\n",
		"quiet":           "default:\n    @just --list\n\n@docs-fe:\n    echo mine\n",
		"parameterized":   "default:\n    @just --list\n\ndocs-build target=\"x\":\n    echo mine\n",
		"with dependency": "default:\n    @just --list\n\ndocs-serve: docs-build\n    echo mine\n",
	}

	for name, own := range justfiles {
		t.Run(name, func(t *testing.T) {
			root := project(t)

			if err := os.WriteFile(filepath.Join(root, "justfile"), []byte(own), 0o600); err != nil {
				t.Fatalf("write justfile: %v", err)
			}

			before := tree(t, root)

			_, err := docs.Generate(context.Background(), newService(t), root, data(root), generator.Options{})
			if err == nil || !strings.Contains(err.Error(), "already defines the") {
				t.Fatalf("Generate = %v, want a docs recipe conflict", err)
			}

			if after := tree(t, root); !maps.Equal(before, after) {
				t.Errorf("project tree changed on conflict\nbefore: %v\nafter:  %v",
					slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
			}
		})
	}
}

// TestMakeDocs_scaffoldsFromTheProjectRoot runs the cobra command end to end
// and proves --title overrides the derived site title.
func TestMakeDocs_scaffoldsFromTheProjectRoot(t *testing.T) {
	root := project(t)
	t.Chdir(root)

	app := hextest.NewApp(t, provider.Generator())

	out, err := runCmd(t, docs.New(app), "--title", "Acme Docs")
	if err != nil {
		t.Fatalf("hex make docs: %v", err)
	}

	if !strings.Contains(out, "docs/wiki/package.json") {
		t.Errorf("output does not report the scaffolded package:\n%s", out)
	}

	assertPresent(t, root, "docs/wiki/content/site.toml", "docs/wiki/package.json")
	assertContains(t, root, "docs/wiki/content/site.toml", `title = "Acme Docs"`)
	assertContains(t, root, "justfile", "docs-build:")
}

// TestMakeDocs_rejectsATitleItCannotQuote proves a title that would break the
// rendered TOML, JSON, or YAML strings is refused before anything is written.
func TestMakeDocs_rejectsATitleItCannotQuote(t *testing.T) {
	root := project(t)
	t.Chdir(root)

	before := tree(t, root)

	for _, title := range []string{`Acme "Quoted" Docs`, "Acme\\Docs", "Acme\x01Docs", "Acme\nDocs"} {
		_, err := runCmd(t, docs.New(hextest.NewApp(t, provider.Generator())), "--title", title)
		if err == nil || !strings.Contains(err.Error(), "invalid site title") {
			t.Fatalf("execute(--title %q) = %v, want an invalid site title error", title, err)
		}
	}

	if after := tree(t, root); !maps.Equal(before, after) {
		t.Errorf("project tree changed on error\nbefore: %v\nafter:  %v",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// TestMakeDocs_requiresAHexProject proves the command fails before writing
// when there is no go.mod to resolve.
func TestMakeDocs_requiresAHexProject(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)

	before := tree(t, dir)

	_, err := runCmd(t, docs.New(hextest.NewApp(t, provider.Generator())))
	if err == nil || !strings.Contains(err.Error(), "go.mod not found") {
		t.Fatalf("execute = %v, want a go.mod-not-found error", err)
	}

	if after := tree(t, dir); !maps.Equal(before, after) {
		t.Errorf("project tree changed on error\nbefore: %v\nafter:  %v",
			slices.Sorted(maps.Keys(before)), slices.Sorted(maps.Keys(after)))
	}
}

// TestTemplateDataFor_humanizesTheModuleName pins the default site title and
// the explicit --title override.
func TestTemplateDataFor_humanizesTheModuleName(t *testing.T) {
	cases := []struct {
		module string
		title  string
		name   string
	}{
		{module: "example.com/demo", title: "Demo", name: "demo"},
		{module: "github.com/you/my-app", title: "My App", name: "my-app"},
		{module: "example.com/foo/v2", title: "Foo", name: "foo"},
		{module: "example.com/éclair-docs", title: "Éclair Docs", name: "éclair-docs"},
	}

	for _, c := range cases {
		got := docs.TemplateDataFor("/projects/demo", c.module, "")
		if got.Title != c.title || got.Name != c.name {
			t.Errorf("TemplateDataFor(%q) = %+v, want name %q title %q", c.module, got, c.name, c.title)
		}
	}

	if got := docs.TemplateDataFor("/projects/demo", "example.com/demo", "Acme Docs"); got.Title != "Acme Docs" {
		t.Errorf("explicit title = %q, want Acme Docs", got.Title)
	}
}
