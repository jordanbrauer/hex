// Package frontend implements `hex make frontend`: emit a web frontend
// toolchain (styling, interactivity, view templates, tests, and provider
// wiring) into an existing hex project.
//
// The scaffolding is the same template set `hex init --frontend` uses; this
// command exists so an existing project can adopt it later, exactly like
// `hex make controller` adds a controller. Templates live under the embedfs
// templates/init/frontend tree.
package frontend

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
	"github.com/jordanbrauer/hex/container"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// Options selects the frontend flavour. The zero value is invalid; use
// DefaultOptions.
type Options struct {
	// Dir is the project root the files are written into.
	Dir string

	// Styling is the CSS solution: "tailwind".
	Styling string

	// Interactivity is the client behaviour stack: "alpine-htmx".
	Interactivity string

	// Templating is the view engine: "gohtml" (default) or "jade" (Pug).
	Templating string

	// Testing is the test runner: "vitest".
	Testing string

	// TS selects the TypeScript + Vite build variant instead of the
	// no-build plain-JS variant.
	TS bool

	// Force overwrites existing files.
	Force bool
}

// DefaultOptions returns the default frontend flavour.
func DefaultOptions() Options {
	return Options{
		Dir:           ".",
		Styling:       "tailwind",
		Interactivity: "alpine-htmx",
		Templating:    "gohtml",
		Testing:       "vitest",
	}
}

// Validate rejects combinations the template set does not support yet.
// New options (scss, react, vue, jest, vite) extend this matrix.
func (o Options) Validate() error {
	switch o.Styling {
	case "tailwind":
	default:
		return fmt.Errorf("frontend: unsupported styling %q (supported: tailwind)", o.Styling)
	}

	switch o.Interactivity {
	case "alpine-htmx":
	default:
		return fmt.Errorf("frontend: unsupported interactivity %q (supported: alpine-htmx)", o.Interactivity)
	}

	switch o.Templating {
	case "gohtml", "jade":
	default:
		return fmt.Errorf("frontend: unsupported templating %q (supported: gohtml, jade)", o.Templating)
	}

	switch o.Testing {
	case "vitest":
	default:
		return fmt.Errorf("frontend: unsupported testing %q (supported: vitest)", o.Testing)
	}

	if o.Dir == "" {
		return fmt.Errorf("frontend: a target directory is required")
	}

	return nil
}

// renderer is the subset of *generator.Service this command uses.
type renderer interface {
	RenderFile(ctx context.Context, templatePath, target string, data any, opts generator.Options) (generator.Action, error)
	WireMarker(path, marker, insertion, detail string, opts generator.Options) (*generator.Action, error)
	WireBefore(path, anchor, insertion, detail string, opts generator.Options) (*generator.Action, error)
	PreflightWire(path, marker, alias, importPath, insertion string) error
}

// Markers, anchors, and insertions the frontend wiring uses. webProviderMarker
// sits inside the web provider's literal; providersMarker is the app's generic
// registration point; webProviderAnchor is the call whose registered provider
// resolves the disk, so the disk provider must precede it.
const (
	webProviderMarker    = "// hex:web-provider"
	providersMarker      = "// hex:providers"
	webProviderAnchor    = "provider.Web(),"
	diskInsertion        = "provider.Disk(),"
	viewInsertion        = "provider.View(),"
	assetsFromInsertion  = "AssetsFrom: assetsFromDisk,"
	publicFilesInsertion = "Configure: publicFiles,"
)

// TemplateData feeds the shared init/frontend templates.
type TemplateData struct {
	ModulePath string
	BinaryName string
	Name       string
	FrontendTS bool
	Templating string
}

// New builds `hex make frontend`.
func New(app *hex.App) *cobra.Command {
	cmd := new(cobra.Command)

	cmd.Use = "frontend"
	cmd.Short = "Add a frontend toolchain (styles, interactivity, views, tests)"
	cmd.Long = long
	cmd.Example = example

	opts := DefaultOptions()

	cmd.Flags().StringVar(&opts.Dir, "dir", ".", "project root to write into")
	cmd.Flags().StringVar(&opts.Styling, "styling", opts.Styling, "styling solution: tailwind")
	cmd.Flags().StringVar(&opts.Interactivity, "interactivity", opts.Interactivity, "client stack: alpine-htmx")
	cmd.Flags().StringVar(&opts.Templating, "templating", opts.Templating, "view engine: gohtml, jade")
	cmd.Flags().StringVar(&opts.Testing, "testing", opts.Testing, "test runner: vitest")
	cmd.Flags().BoolVar(&opts.TS, "ts", false, "TypeScript + Vite build variant")
	cmd.Flags().BoolVar(&opts.Force, "force", false, "overwrite existing files")

	cmd.RunE = func(cmd *cobra.Command, args []string) error {
		svc, err := container.Make[*generator.Service](app, "generator")
		if err != nil {
			return err
		}

		data, err := templateDataFor(opts.Dir)
		if err != nil {
			return err
		}

		return Generate(cmd.Context(), svc, opts, data)
	}

	return cmd
}

// templateDataFor reads the project's module path and binary name so the
// generated imports and package names match the app.
func templateDataFor(dir string) (TemplateData, error) {
	data := TemplateData{
		ModulePath: modulePath(dir),
		BinaryName: filepath.Base(filepath.Clean(dir)),
		Name:       filepath.Base(filepath.Clean(dir)),
	}

	if data.BinaryName == "." || data.BinaryName == "" {
		data.BinaryName = "app"
		data.Name = "app"
	}

	return data, nil
}

// modulePath reads the module path from the project's go.mod, best effort.
func modulePath(dir string) string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod")) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil {
		return "example.com/app"
	}

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "module ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "module "))
		}
	}

	return "example.com/app"
}

// Generate writes the frontend scaffolding into opts.Dir and wires it into
// the app.
func Generate(ctx context.Context, svc renderer, opts Options, data TemplateData) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	data.FrontendTS = opts.TS
	data.Templating = opts.Templating

	if err := preflightWiring(opts.Dir, svc); err != nil {
		return err
	}

	if SessionCSRFConfigured(opts.Dir) {
		if err := PreflightAuthForms(opts.Dir); err != nil {
			return err
		}
	}

	gopts := generator.Options{Force: opts.Force}

	// config/disk.toml is the app's own disk configuration, not a frontend
	// template: an app that already configures disks keeps them (it only needs
	// a [disks.web] entry rooted at dist/web) instead of losing them to
	// --force.
	diskConfig := filepath.Join(opts.Dir, "config", "disk.toml")
	_, diskErr := os.Stat(diskConfig)
	keepDiskConfig := diskErr == nil

	for _, spec := range FileSpecs(opts) {
		if keepDiskConfig && spec.Target == diskConfig {
			continue
		}

		if _, err := svc.RenderFile(ctx, spec.Template, spec.Target, data, gopts); err != nil {
			return err
		}
	}

	if err := AppendGitignore(opts.Dir, gopts); err != nil {
		return err
	}

	if SessionCSRFConfigured(opts.Dir) {
		if _, err := InjectAuthForms(svc, opts.Dir, gopts); err != nil {
			return err
		}
	}

	return Wire(svc, opts.Dir, gopts)
}

// preflightWiring refuses a project the wiring cannot reach before any file is
// written — a partial scaffold is worse than none. Only an existing app/boot.go
// commits the run to wiring; a non-hex directory gets files and nothing else.
func preflightWiring(dir string, svc renderer) error {
	boot := filepath.Join(dir, "app", "boot.go")
	if _, err := os.Stat(boot); err != nil {
		return nil //nolint:nilerr // no boot.go means no hex app to wire into; the files still make sense
	}

	web := filepath.Join(dir, "app", "provider", "web.go")
	if _, err := os.Stat(web); err != nil {
		return fmt.Errorf("frontend: %s not found; the frontend mounts its build through the web provider — scaffold the project with `hex init --web` first", web)
	}

	if err := svc.PreflightWire(web, webProviderMarker, "", "", assetsFromInsertion); err != nil {
		return fmt.Errorf("%w (add the marker to app/provider/web.go, or copy the provider from a fresh `hex init --web` scaffold)", err)
	}

	if err := svc.PreflightWire(boot, providersMarker, "", "", viewInsertion); err != nil {
		return err
	}

	return svc.PreflightWire(boot, webProviderAnchor, "", "", diskInsertion)
}

// webHooks are the fields the frontend sets on the web provider, each with the
// value identifier that means it is already wired. Presence is matched on the
// identifier alone: gofmt re-aligns the value column when another provider
// field is longer, so the inserted line's spacing is not stable.
var webHooks = []struct {
	insertion string
	present   string
	detail    string
}{
	{assetsFromInsertion, "assetsFromDisk,", "mounted the built frontend asset set"},
	{publicFilesInsertion, "publicFiles,", "served hand-authored web/public files"},
}

// Wire registers the generated frontend with the app. The disk that serves
// dist/web has to register before the web provider, which resolves it during
// its own Register, so it is inserted above provider.Web() rather than above
// the providers marker; the web provider gains the two hooks
// app/provider/frontend.go defines; the view provider goes above the marker.
// Every step is idempotent, so hex init (which renders the same tree in one
// pass) and a later `hex make frontend` converge on the same files.
func Wire(svc renderer, dir string, opts generator.Options) error {
	boot := filepath.Join(dir, "app", "boot.go")
	if _, err := os.Stat(boot); err != nil {
		return nil //nolint:nilerr // no boot.go: the files are written but there is nothing to wire into
	}

	if err := wireWebProvider(svc, filepath.Join(dir, "app", "provider", "web.go"), opts); err != nil {
		return err
	}

	if _, err := svc.WireBefore(boot, webProviderAnchor, diskInsertion, "registered the frontend disk provider", opts); err != nil {
		return err
	}

	if _, err := svc.WireMarker(boot, providersMarker, viewInsertion, "registered web view provider", opts); err != nil {
		return err
	}

	return nil
}

// wireWebProvider sets the hooks above the web provider's marker, skipping the
// ones already present.
func wireWebProvider(svc renderer, path string, opts generator.Options) error {
	source, err := os.ReadFile(path) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	for _, hook := range webHooks {
		if bytes.Contains(source, []byte(hook.present)) {
			continue
		}

		if _, err := svc.WireMarker(path, webProviderMarker, hook.insertion, hook.detail, opts); err != nil {
			return err
		}
	}

	return nil
}

// gitignoreEntries are the frontend install and build outputs
// AppendGitignore adds to .gitignore. The build writes dist/ (dist/web), which
// is generated output for the whole app — goreleaser uses the same directory —
// so one ignore line covers every variant; nothing under web/ is generated.
func gitignoreEntries() []string {
	return []string{
		"node_modules/",
		"pnpm-debug.log",
		"npm-debug.log",
		"yarn-error.log",
		"/dist/",
	}
}

// AppendGitignore adds the frontend install and build outputs missing from
// dir/.gitignore, creating the file when absent. Appending is idempotent and
// never refuses an existing .gitignore: `hex make frontend` runs against a
// project `hex init` already gave one, and the files it just wrote must stay
// trackable. opts.DryRun suppresses the write; Force is irrelevant here because
// the merge preserves every existing line.
func AppendGitignore(dir string, opts generator.Options) error {
	path := filepath.Join(dir, ".gitignore")

	current, err := os.ReadFile(path) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil && !os.IsNotExist(err) {
		return err
	}

	have := map[string]bool{}
	for _, line := range strings.Split(string(current), "\n") {
		have[strings.TrimSpace(line)] = true
	}

	var missing []string

	for _, e := range gitignoreEntries() {
		if !have[e] {
			missing = append(missing, e)
		}
	}

	if len(missing) == 0 {
		return nil
	}

	content := strings.TrimRight(string(current), "\n")
	if content != "" {
		content += "\n\n"
	}

	content += "# Frontend build output — regenerate with your build task\n"
	content += strings.Join(missing, "\n") + "\n"

	if opts.DryRun {
		return nil
	}

	if err := os.WriteFile(path, []byte(content), 0o644); err != nil { //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}

// FileSpec maps one template to one target path.
type FileSpec struct {
	Template string
	Target   string
}

// FileSpecs lists the frontend template→target jobs for the chosen flavour.
// Shared with hex init --frontend so both generators emit the same set. The
// source tree is collocated under web/: package.json and the build config sit
// beside views/, resources/, and public/, and the build writes dist/web.
func FileSpecs(opts Options) []FileSpec {
	const base = "templates/init/frontend"

	web := filepath.Join(opts.Dir, "web")

	specs := []FileSpec{
		{base + "/package.json.tmpl", filepath.Join(web, "package.json")},
		{base + "/biome.json.tmpl", filepath.Join(web, "biome.json")},
		{base + "/vitest.config.js.tmpl", filepath.Join(web, "vitest.config.js")},
		{base + "/resources_css_app.css.tmpl", filepath.Join(web, "resources", "css", "app.css")},
		{base + "/web_views_embed.go.tmpl", filepath.Join(web, "views", "views.go")},
		{base + "/public_gitkeep.tmpl", filepath.Join(web, "public", ".gitkeep")},
		{base + "/provider_view.go.tmpl", filepath.Join(opts.Dir, "app", "provider", "view.go")},
		{base + "/provider_disk.go.tmpl", filepath.Join(opts.Dir, "app", "provider", "disk.go")},
		{base + "/provider_frontend.go.tmpl", filepath.Join(opts.Dir, "app", "provider", "frontend.go")},
		{base + "/disk.toml.tmpl", filepath.Join(opts.Dir, "config", "disk.toml")},
		{base + "/controller_home.go.tmpl", filepath.Join(opts.Dir, "app", "controller", "home.go")},
	}

	if opts.Templating == "jade" {
		specs = append(specs,
			FileSpec{base + "/web_views_layouts_main.pug.tmpl", filepath.Join(web, "views", "layouts", "main.pug")},
			FileSpec{base + "/web_views_pages_home.pug.tmpl", filepath.Join(web, "views", "pages", "home.pug")},
			FileSpec{base + "/web_views_partials_greeting.pug.tmpl", filepath.Join(web, "views", "partials", "greeting.pug")},
		)
	} else {
		specs = append(specs,
			FileSpec{base + "/web_views_layouts_main.gotmpl.tmpl", filepath.Join(web, "views", "layouts", "main.gotmpl")},
			FileSpec{base + "/web_views_pages_home.gotmpl.tmpl", filepath.Join(web, "views", "pages", "home.gotmpl")},
		)
	}

	if opts.TS {
		specs = append(specs,
			FileSpec{base + "/tsconfig.json.tmpl", filepath.Join(web, "tsconfig.json")},
			FileSpec{base + "/vite.config.js.tmpl", filepath.Join(web, "vite.config.js")},
			FileSpec{base + "/resources_js_app.ts.tmpl", filepath.Join(web, "resources", "js", "app.ts")},
			FileSpec{base + "/resources_js_csrf.ts.tmpl", filepath.Join(web, "resources", "js", "csrf.ts")},
		)
	} else {
		specs = append(specs,
			FileSpec{base + "/resources_js_app.js.tmpl", filepath.Join(web, "resources", "js", "app.js")},
			FileSpec{base + "/resources_js_csrf.js.tmpl", filepath.Join(web, "resources", "js", "csrf.js")},
		)
	}

	return specs
}
