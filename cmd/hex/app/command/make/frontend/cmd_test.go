package frontend_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/cmd/hex/infrastructure/embedfs"
)

// newService builds a generator service over the embedded template tree.
func newService(t *testing.T) *generator.Service {
	t.Helper()

	return generator.NewService(embedfs.New())
}

// project seeds a minimal hex project (go.mod + boot.go with the providers
// marker) so generation has somewhere to wire into.
func project(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.26\n",
		"app/boot.go": `package app

func Boot(kernel any) error {
	return kernel.Register(
		// hex:providers
	)
}
`,
		".gitignore": "dist/\n",
	}

	for name, body := range files {
		p := filepath.Join(dir, name)

		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}

		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}

	return dir
}

func TestGenerate_defaultFlavourWritesTheFrontendProject(t *testing.T) {
	dir := project(t)

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	read := func(rel string) string {
		t.Helper()

		data, err := os.ReadFile(filepath.Join(dir, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			t.Fatalf("missing %s: %v", rel, err)
		}

		return string(data)
	}

	pkg := read("package.json")
	for _, want := range []string{`"alpinejs"`, `"htmx.org"`, `"tailwindcss"`, `"vitest"`, `"packageManager": "pnpm@9.15.0"`} {
		if !strings.Contains(pkg, want) {
			t.Errorf("package.json missing %q", want)
		}
	}

	if views := read("web/views/layouts/main.gotmpl"); !strings.Contains(views, "htmx") {
		t.Errorf("layout missing htmx wiring: %.200q", views)
	}

	if provider := read("app/provider/view.go"); !strings.Contains(provider, "viewprovider") {
		t.Errorf("view provider missing: %.200q", provider)
	}

	// Wired above the providers marker.
	boot := read("app/boot.go")
	if !strings.Contains(boot, "provider.View(),") {
		t.Errorf("View provider not wired into boot.go:\n%s", boot)
	}

	markerAt := strings.Index(boot, "// hex:providers")
	wiredAt := strings.Index(boot, "provider.View(),")
	if markerAt < 0 || wiredAt > markerAt {
		t.Errorf("wiring not above the marker")
	}

	// gitignore got the build outputs appended without losing its entry,
	// and without ignoring public/js/app.js — hand-written source in the
	// no-build variant.
	gitignore := read(".gitignore")
	for _, want := range []string{"dist/", "node_modules/", "public/css/app.css", "public/vendor/"} {
		if !strings.Contains(gitignore, want) {
			t.Errorf(".gitignore missing %q:\n%s", want, gitignore)
		}
	}

	for _, unwanted := range []string{"public/js/", "public/js/app.js"} {
		if strings.Contains(gitignore, unwanted) {
			t.Errorf(".gitignore ignores %q, which the JS variant writes as source:\n%s", unwanted, gitignore)
		}
	}
}

func TestGenerate_tsVariantEmitsViteAndTypescript(t *testing.T) {
	dir := project(t)

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.TS = true
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	for _, rel := range []string{"vite.config.js", "tsconfig.json", "resources/js/app.ts"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("TS variant missing %s: %v", rel, err)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "public/js/app.js")); err == nil {
		t.Error("TS variant must not emit the no-build plain-JS entry")
	}

	// Vite owns public/js in the TS variant, so its outputs are ignored —
	// but the hand-written inputs under resources/ stay tracked.
	gitignore := readFile(t, dir, ".gitignore")
	for _, want := range []string{"public/js/app.js", "public/js/manifest.json", "public/css/app.css"} {
		if !strings.Contains(gitignore, want) {
			t.Errorf(".gitignore missing Vite output %q:\n%s", want, gitignore)
		}
	}

	if strings.Contains(gitignore, "public/js/\n") {
		t.Errorf(".gitignore ignores the whole public/js directory:\n%s", gitignore)
	}
}

func TestGenerate_refusesUnsupportedOptions(t *testing.T) {
	cases := map[string]func(*frontend.Options){
		"styling":       func(o *frontend.Options) { o.Styling = "scss" },
		"interactivity": func(o *frontend.Options) { o.Interactivity = "react" },
		"templating":    func(o *frontend.Options) { o.Templating = "jade" },
		"testing":       func(o *frontend.Options) { o.Testing = "jest" },
	}

	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			opts := frontend.DefaultOptions()
			opts.Dir = t.TempDir()
			mutate(&opts)

			err := frontend.Generate(context.Background(), newService(t), opts, frontend.TemplateData{})
			if err == nil || !strings.Contains(err.Error(), "unsupported") {
				t.Fatalf("Generate(%s) = %v, want unsupported-option error", name, err)
			}
		})
	}
}

// TestGenerate_appendsGitignoreWithoutForce proves adopting the frontend in an
// existing project (which hex init always gives a .gitignore) succeeds without
// --force: the append is idempotent, so it must not trip the overwrite guard,
// and running it twice must not duplicate entries.
func TestGenerate_appendsGitignoreWithoutForce(t *testing.T) {
	dir := project(t)

	opts := frontend.DefaultOptions()
	opts.Dir = dir

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate without --force: %v", err)
	}

	gitignore := readFile(t, dir, ".gitignore")
	if !strings.Contains(gitignore, "dist/") {
		t.Errorf("append dropped the pre-existing entry:\n%s", gitignore)
	}

	if got := strings.Count(gitignore, "node_modules/"); got != 1 {
		t.Errorf(".gitignore has %d node_modules/ entries, want 1:\n%s", got, gitignore)
	}

	// A later adoption of the same stack appends nothing.
	if err := frontend.AppendGitignore(dir, false, generator.Options{}); err != nil {
		t.Fatalf("second AppendGitignore: %v", err)
	}

	if got := strings.Count(readFile(t, dir, ".gitignore"), "# Frontend build output"); got != 1 {
		t.Errorf("second run appended the block again (%d headers)", got)
	}
}

// readFile returns dir/rel's contents, failing the test when it is absent.
func readFile(t *testing.T, dir, rel string) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(dir, rel)) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
	if err != nil {
		t.Fatalf("missing %s: %v", rel, err)
	}

	return string(data)
}

func TestGenerate_skipsWiringWhenBootIsAbsent(t *testing.T) {
	dir := t.TempDir()

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	if _, err := os.Stat(filepath.Join(dir, "package.json")); err != nil {
		t.Errorf("generation failed without boot.go: %v", err)
	}
}
