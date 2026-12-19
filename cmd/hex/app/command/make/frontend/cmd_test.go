package frontend_test

import (
	"bytes"
	"context"
	"html/template"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jordanbrauer/hex/cmd/hex/app/command/make/frontend"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/cmd/hex/infrastructure/embedfs"
	"github.com/jordanbrauer/hex/view"
	"github.com/jordanbrauer/hex/view/jade"
)

// newService builds a generator service over the embedded template tree.
func newService(t *testing.T) *generator.Service {
	t.Helper()

	return generator.NewService(embedfs.New())
}

// project seeds a minimal hex project so generation has somewhere to wire into:
// a go.mod, a boot.go with the providers marker and the web provider registered,
// and the web provider file the frontend mounts its build through.
func project(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()

	files := map[string]string{
		"go.mod": "module example.com/demo\n\ngo 1.26\n",
		"app/boot.go": `package app

func Boot(kernel any) error {
	return kernel.Register(
		provider.Log(),
		provider.Web(),
		// hex:providers
	)
}
`,
		"app/provider/web.go": `package provider

func Web() *provider.Provider {
	return &provider.Provider{
		Namespace: "server",
		// hex:web-provider
	}
}
`,
		".gitignore": "/dist/\n",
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

// writeProjectFile writes one seeded project file under dir.
func writeProjectFile(t *testing.T, dir, rel, body string) {
	t.Helper()

	path := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir for %s: %v", rel, err)
	}

	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", rel, err)
	}
}

// generate writes the frontend into dir with the given flavour, failing the
// test on any error.
func generate(t *testing.T, dir string, ts bool) {
	t.Helper()

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.TS = ts
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
}

// assertContains fails the test when dir/rel is missing any of wants.
func assertContains(t *testing.T, dir, rel string, wants ...string) {
	t.Helper()

	body := readFile(t, dir, rel)

	for _, want := range wants {
		if !strings.Contains(body, want) {
			t.Errorf("%s missing %q:\n%s", rel, want, body)
		}
	}
}

// assertAbsent fails the test when any dir/rel exists.
func assertAbsent(t *testing.T, dir string, rels ...string) {
	t.Helper()

	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(dir, rel)); err == nil {
			t.Errorf("%s must not exist", rel)
		}
	}
}

// assertPresent fails the test when any dir/rel is missing.
func assertPresent(t *testing.T, dir string, rels ...string) {
	t.Helper()

	for _, rel := range rels {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("missing %s: %v", rel, err)
		}
	}
}

// TestGenerate_collocatesTheFrontendUnderWeb proves the frontend source lives in
// one web/ tree, with the package and build config beside views, resources and
// public — and nothing written to a root resources/ or public/ tree.
func TestGenerate_collocatesTheFrontendUnderWeb(t *testing.T) {
	dir := project(t)

	generate(t, dir, false)

	assertPresent(t, dir,
		"web/package.json",
		"web/biome.json",
		"web/vitest.config.js",
		"web/resources/js/app.js",
		"web/resources/css/app.css",
		"web/views/views.go",
		"web/public/.gitkeep",
	)

	assertAbsent(t, dir, "resources", "public", "package.json", "vite.config.js")

	assertContains(t, dir, "web/package.json",
		`"alpinejs"`, `"htmx.org"`, `"tailwindcss"`, `"vitest"`, `"packageManager": "pnpm@9.15.0"`)
	assertContains(t, dir, "web/views/layouts/main.gotmpl", `asset "css/app.css"`, `<meta name="csrf-token" content="{{ csrfToken }}">`, `asset "js/csrf.js"`)
	assertContains(t, dir, "web/resources/js/csrf.js", "X-CSRF-Token", "X-XSRF-TOKEN", "__Host-XSRF-TOKEN", "htmx:configRequest", "csrfFetch")
	assertContains(t, dir, "web/views/pages/home.gotmpl", "<!-- hex:auth-forms -->")
	assertContains(t, dir, "app/provider/view.go", "viewprovider")
	assertContains(t, dir, "web/views/views.go", "//go:embed all:*")
	assertNotContains(t, dir, "web/views/views.go", "//go:embed layouts pages")
}

// TestGenerate_configuresTheDistWebDisk proves the build output is a configured
// disk the web provider resolves, not a directory the app serves by path.
func TestGenerate_configuresTheDistWebDisk(t *testing.T) {
	dir := project(t)

	generate(t, dir, false)

	assertContains(t, dir, "config/disk.toml", `default = "web"`, `[disks.web]`, `root = "dist/web"`)
	assertContains(t, dir, "app/provider/frontend.go",
		`container.Make[disk.Disk](app, "disk.web")`, `os.DirFS("web/public")`)
}

// TestGenerate_keepsAnExistingDiskConfig proves config/disk.toml is treated as
// the app's own configuration: an app that already defines disks keeps them
// through --force and adds its own [disks.web] entry.
func TestGenerate_keepsAnExistingDiskConfig(t *testing.T) {
	dir := project(t)

	own := `default = "uploads"

[disks.uploads]
driver = "local"
root = "storage/uploads"
`

	path := filepath.Join(dir, "config", "disk.toml")
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}

	if err := os.WriteFile(path, []byte(own), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}

	generate(t, dir, false)

	if got := readFile(t, dir, "config/disk.toml"); got != own {
		t.Errorf("config/disk.toml was overwritten:\n%s", got)
	}
}

// TestGenerate_wiresTheProviderOrderAndHooks proves the disk registers before
// the web provider that resolves it, the web provider gains both frontend hooks,
// and the view provider lands above the providers marker.
func TestGenerate_wiresTheProviderOrderAndHooks(t *testing.T) {
	dir := project(t)

	generate(t, dir, false)

	boot := readFile(t, dir, "app/boot.go")

	diskAt := strings.Index(boot, "provider.Disk(),")
	if diskAt < 0 {
		t.Fatalf("app/boot.go does not register provider.Disk():\n%s", boot)
	}

	if webAt := strings.Index(boot, "provider.Web(),"); diskAt > webAt {
		t.Errorf("provider.Disk() must register before provider.Web():\n%s", boot)
	}

	markerAt := strings.Index(boot, "// hex:providers")
	if viewAt := strings.Index(boot, "provider.View(),"); markerAt < 0 || viewAt > markerAt {
		t.Errorf("provider.View() is not wired above the providers marker:\n%s", boot)
	}

	assertContains(t, dir, "app/provider/web.go",
		"AssetsFrom: assetsFromDisk,", "Configure:  publicFiles,", "// hex:web-provider")
}

// TestGenerate_ignoresOnlyGeneratedOutput proves .gitignore ignores the
// generated dist/ tree and keeps the hand-authored web/ sources tracked.
func TestGenerate_ignoresOnlyGeneratedOutput(t *testing.T) {
	dir := project(t)

	generate(t, dir, false)

	gitignore := readFile(t, dir, ".gitignore")

	for _, want := range []string{"/dist/", "node_modules/"} {
		if !strings.Contains(gitignore, want) {
			t.Errorf(".gitignore missing %q:\n%s", want, gitignore)
		}
	}

	for _, unwanted := range []string{"web/", "public/", "resources/"} {
		if strings.Contains(gitignore, unwanted) {
			t.Errorf(".gitignore ignores %q, which is hand-authored source:\n%s", unwanted, gitignore)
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

	for _, rel := range []string{"web/vite.config.js", "web/tsconfig.json", "web/resources/js/app.ts"} {
		if _, err := os.Stat(filepath.Join(dir, rel)); err != nil {
			t.Errorf("TS variant missing %s: %v", rel, err)
		}
	}

	if _, err := os.Stat(filepath.Join(dir, "web/resources/js/app.js")); err == nil {
		t.Error("TS variant must not emit the no-build plain-JS entry")
	}

	// Vite writes ../dist/web; the config must not use publicDir or a public/
	// outDir, which would make web/public build output.
	vite := readFile(t, dir, "web/vite.config.js")
	for _, want := range []string{`outDir: "../dist/web"`, "publicDir: false"} {
		if !strings.Contains(vite, want) {
			t.Errorf("vite.config.js missing %q:\n%s", want, vite)
		}
	}

	if strings.Contains(vite, `outDir: "public"`) {
		t.Errorf("vite.config.js still builds into public/:\n%s", vite)
	}
}

func TestGenerate_jadeScaffoldsPugViewsAndPreprocessors(t *testing.T) {
	for _, tc := range []struct {
		name string
		ts   bool
	}{
		{name: "js", ts: false},
		{name: "ts", ts: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := project(t)
			generateJade(t, dir, tc.ts)
			assertJadeScaffold(t, dir, tc.ts)
			assertJadeRenders(t, dir, tc.ts)
		})
	}
}

func generateJade(t *testing.T, dir string, ts bool) {
	t.Helper()

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.TS = ts
	opts.Templating = "jade"
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}
}

func assertJadeScaffold(t *testing.T, dir string, ts bool) {
	t.Helper()

	assertPresent(t, dir,
		"web/views/layouts/main.pug",
		"web/views/pages/home.pug",
		"web/views/partials/greeting.pug",
		"web/views/views.go",
	)
	assertAbsent(t, dir,
		"web/views/layouts/main.gotmpl",
		"web/views/pages/home.gotmpl",
	)
	assertContains(t, dir, "app/provider/view.go",
		"jade.New(views.Files)",
		`view.WithPreprocessor(".pug", compiler.Preprocess)`,
		`view.WithPreprocessor(".jade", compiler.Preprocess)`,
	)
	assertContains(t, dir, "app/controller/home.go",
		"web/views/pages/home.pug",
		"web/views/partials/greeting.pug",
	)
	assertContains(t, dir, "web/views/layouts/main.pug",
		`link(rel="stylesheet" href=asset("css/app.css"))`,
		`meta(name="csrf-token" content=csrfToken())`,
	)
	assertContains(t, dir, "web/views/pages/home.pug", "// hex:auth-forms")

	if ts {
		assertContains(t, dir, "web/views/layouts/main.pug", `type="module"`, `asset("js/app.js")`)
		return
	}

	assertContains(t, dir, "web/views/layouts/main.pug", `asset("vendor/htmx.min.js")`, `asset("js/csrf.js")`, `asset("js/app.js")`)
	assertContains(t, dir, "web/resources/js/csrf.js", "htmx:configRequest", "X-CSRF-Token")
}

func assertJadeRenders(t *testing.T, dir string, ts bool) {
	t.Helper()

	views := os.DirFS(filepath.Join(dir, "web", "views"))
	compiler := jade.New(views)
	engine, err := view.New(views,
		view.WithPreprocessor(".pug", compiler.Preprocess),
		view.WithPreprocessor(".jade", compiler.Preprocess),
		view.WithFuncs(template.FuncMap{
			"asset":     func(name string) string { return "/assets/" + name },
			"csrfToken": func() string { return "tok-123" },
			"csrfField": func() template.HTML {
				return template.HTML(`<input type="hidden" name="_csrf" value="tok-123">`)
			},
		}),
	)
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	var home bytes.Buffer
	if err := engine.Render(nil, &home, "pages/home", map[string]any{
		"Title":   "demo",
		"Heading": "Welcome to demo",
		"Message": "Edit web/views/pages/home.pug and refresh — no rebuild needed.",
	}); err != nil {
		t.Fatalf("render pages/home: %v", err)
	}

	wants := []string{
		`href="/assets/css/app.css"`,
		`<meta name="csrf-token" content="tok-123"/>`,
		`Welcome to demo`,
		`x-data="{ count: 0 }"`,
		`@click="count++"`,
		`hx-get="/greet"`,
		`x-text="count"`,
		`<div id="greeting" class="mt-6 text-slate-700">`,
	}

	if ts {
		wants = append(wants, `src="/assets/js/app.js"`, `type="module"`)
	} else {
		wants = append(wants, `src="/assets/js/csrf.js"`)
	}

	for _, want := range wants {
		if !strings.Contains(home.String(), want) {
			t.Errorf("rendered home missing %q:\n%s", want, home.String())
		}
	}

	var greeting bytes.Buffer
	if err := engine.Render(nil, &greeting, "partials/greeting", map[string]any{
		"Name": "friend",
		"Time": "5:00PM",
	}); err != nil {
		t.Fatalf("render partials/greeting: %v", err)
	}

	if !strings.Contains(greeting.String(), "Hello, friend — server said hi at 5:00PM.") {
		t.Errorf("rendered greeting = %q", greeting.String())
	}
}

func TestGenerate_rendersGotmplViewsWithInertCSRFMeta(t *testing.T) {
	dir := project(t)

	generate(t, dir, false)

	views := os.DirFS(filepath.Join(dir, "web", "views"))
	engine, err := view.New(views, view.WithFuncs(template.FuncMap{
		"asset":     func(name string) string { return "/assets/" + name },
		"csrfToken": func() string { return "" },
		"csrfField": func() template.HTML { return "" },
	}))
	if err != nil {
		t.Fatalf("view.New: %v", err)
	}

	var home bytes.Buffer
	if err := engine.Render(nil, &home, "pages/home", map[string]any{
		"Title":   "demo",
		"Heading": "Welcome to demo",
		"Message": "Edit web/views/pages/home.gotmpl and refresh — no rebuild needed.",
	}); err != nil {
		t.Fatalf("render pages/home: %v", err)
	}

	body := home.String()
	for _, want := range []string{
		`<meta name="csrf-token" content="">`,
		`href="/assets/css/app.css"`,
		`src="/assets/js/csrf.js"`,
		`hx-get="/greet"`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("rendered home missing %q:\n%s", want, body)
		}
	}

	for _, unwanted := range []string{`action="/login"`, `action="/logout"`, `name="_csrf"`} {
		if strings.Contains(body, unwanted) {
			t.Errorf("no-auth home unexpectedly contains %q:\n%s", unwanted, body)
		}
	}

	assertContains(t, dir, "web/views/pages/home.gotmpl", "<!-- hex:auth-forms -->")
}

//nolint:gocognit // two templating variants asserting forms, idempotence, and helper fields.
func TestGenerate_addsAuthFormsWhenSessionCSRFConfigured(t *testing.T) {
	for _, templating := range []string{"gohtml", "jade"} {
		t.Run(templating, func(t *testing.T) {
			dir := project(t)
			writeProjectFile(t, dir, "config/auth.toml", "guard = \"session\"\nprovider = \"custom\"\n")

			opts := frontend.DefaultOptions()
			opts.Dir = dir
			opts.Templating = templating
			opts.Force = true

			if err := frontend.Generate(context.Background(), newService(t), opts,
				frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
				t.Fatalf("Generate: %v", err)
			}

			rel := "web/views/pages/home.gotmpl"
			if templating == "jade" {
				rel = "web/views/pages/home.pug"
			}

			body := readFile(t, dir, rel)
			for _, want := range []string{`action="/login"`, `action="/logout"`, `name="identifier"`, `name="password"`} {
				if templating == "jade" {
					if !strings.Contains(body, want) {
						t.Errorf("%s missing %q:\n%s", rel, want, body)
					}
				} else if !strings.Contains(body, want) {
					t.Errorf("%s missing %q:\n%s", rel, want, body)
				}
			}

			if templating == "jade" {
				if got := strings.Count(body, "csrfField()"); got != 2 {
					t.Errorf("Pug auth forms csrfField() count = %d, want 2:\n%s", got, body)
				}
			} else if got := strings.Count(body, "{{ csrfField }}"); got != 2 {
				t.Errorf("gotmpl auth forms csrfField count = %d, want 2:\n%s", got, body)
			}

			if got := strings.Count(body, `action="/login"`); got != 1 {
				t.Errorf("login form count = %d, want 1", got)
			}

			if err := frontend.Generate(context.Background(), newService(t), opts,
				frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
				t.Fatalf("second Generate: %v", err)
			}

			if got := strings.Count(readFile(t, dir, rel), `action="/login"`); got != 1 {
				t.Errorf("second run duplicated auth forms (%d login forms)", got)
			}
		})
	}

	t.Run("auth provider fallback", func(t *testing.T) {
		dir := project(t)
		writeProjectFile(t, dir, "app/provider/auth.go", "package provider\n\nfunc csrfSetup() { _ = csrf.New(csrf.Options{}) }\n")

		generate(t, dir, false)

		assertContains(t, dir, "web/views/pages/home.gotmpl",
			`action="/login"`, `action="/logout"`, "{{ csrfField }}")
	})
}

func TestGenerate_tsEmitsCSRFModuleAndImportsIt(t *testing.T) {
	dir := project(t)

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.TS = true
	opts.Force = true

	if err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
		t.Fatalf("Generate: %v", err)
	}

	assertPresent(t, dir, "web/resources/js/csrf.ts")
	assertAbsent(t, dir, "web/resources/js/csrf.js")
	assertContains(t, dir, "web/resources/js/csrf.ts",
		"export function csrfToken", "export function csrfFetch", "export function xsrfHeaders",
		"htmx:configRequest", "X-CSRF-Token", "X-XSRF-TOKEN", "__Host-XSRF-TOKEN")
	assertContains(t, dir, "web/resources/js/app.ts", `from "./csrf"`, "installCSRF()")
	assertContains(t, dir, "web/views/layouts/main.gotmpl",
		`<meta name="csrf-token" content="{{ csrfToken }}">`, `type="module"`)
	assertNotContains(t, dir, "web/views/layouts/main.gotmpl", `asset "js/csrf.js"`)
}

func TestGenerate_refusesUnsupportedOptions(t *testing.T) {
	cases := map[string]func(*frontend.Options){
		"styling":       func(o *frontend.Options) { o.Styling = "scss" },
		"interactivity": func(o *frontend.Options) { o.Interactivity = "react" },
		"templating":    func(o *frontend.Options) { o.Templating = "pug" },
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
	if !strings.Contains(gitignore, "/dist/") {
		t.Errorf("append dropped the pre-existing entry:\n%s", gitignore)
	}

	if got := strings.Count(gitignore, "node_modules/"); got != 1 {
		t.Errorf(".gitignore has %d node_modules/ entries, want 1:\n%s", got, gitignore)
	}

	// A later adoption of the same stack appends nothing.
	if err := frontend.AppendGitignore(dir, generator.Options{}); err != nil {
		t.Fatalf("second AppendGitignore: %v", err)
	}

	if got := strings.Count(readFile(t, dir, ".gitignore"), "# Frontend build output"); got != 1 {
		t.Errorf("second run appended the block again (%d headers)", got)
	}
}

// TestGenerate_wiringIsIdempotent proves re-running the generator with --force
// rewrites the files but never duplicates a registration: the disk stays before
// the web provider, and the provider hooks and view registration appear once.
func TestGenerate_wiringIsIdempotent(t *testing.T) {
	dir := project(t)

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.Force = true

	generate := func() {
		t.Helper()

		if err := frontend.Generate(context.Background(), newService(t), opts,
			frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"}); err != nil {
			t.Fatalf("Generate: %v", err)
		}
	}

	generate()

	boot := readFile(t, dir, "app/boot.go")
	web := readFile(t, dir, "app/provider/web.go")

	generate()

	for name, body := range map[string]string{"app/boot.go": boot, "app/provider/web.go": web} {
		path := filepath.Join(dir, name)

		data, err := os.ReadFile(path) //nolint:gosec // G304: path is built by the test itself (scratch dir or checked-in fixture)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}

		if string(data) != body {
			t.Errorf("%s changed on the second run:\n--- before\n%s\n--- after\n%s", name, body, data)
		}
	}

	for insertion, want := range map[string]int{
		"provider.Disk(),":            1,
		"provider.View(),":            1,
		"AssetsFrom: assetsFromDisk,": 1,
		"Configure:  publicFiles,":    1,
	} {
		if got := strings.Count(boot+web, insertion); got != want {
			t.Errorf("%q appears %d times, want %d", insertion, got, want)
		}
	}
}

// TestGenerate_refusesAProjectWithoutAWebProvider proves the generator fails
// before writing anything when there is no web provider to mount its build
// through, rather than leaving a tree that cannot serve its own frontend.
func TestGenerate_refusesAProjectWithoutAWebProvider(t *testing.T) {
	dir := project(t)

	if err := os.Remove(filepath.Join(dir, "app", "provider", "web.go")); err != nil {
		t.Fatalf("remove web provider: %v", err)
	}

	opts := frontend.DefaultOptions()
	opts.Dir = dir
	opts.Force = true

	err := frontend.Generate(context.Background(), newService(t), opts,
		frontend.TemplateData{ModulePath: "example.com/demo", BinaryName: "demo", Name: "demo"})
	if err == nil || !strings.Contains(err.Error(), "web provider") {
		t.Fatalf("Generate without a web provider = %v, want a web-provider error", err)
	}

	if _, statErr := os.Stat(filepath.Join(dir, "web", "package.json")); statErr == nil {
		t.Error("Generate wrote files before refusing the project")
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

	if _, err := os.Stat(filepath.Join(dir, "web", "package.json")); err != nil {
		t.Errorf("generation failed without boot.go: %v", err)
	}
}

// assertNotContains fails the test when dir/rel contains any unwanted string.
func assertNotContains(t *testing.T, dir, rel string, unwanted ...string) {
	t.Helper()

	body := readFile(t, dir, rel)

	for _, w := range unwanted {
		if strings.Contains(body, w) {
			t.Errorf("%s unexpectedly contains %q:\n%s", rel, w, body)
		}
	}
}
