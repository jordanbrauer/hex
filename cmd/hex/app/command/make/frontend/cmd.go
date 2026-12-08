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

	// Templating is the view engine: "gohtml".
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
// New options (scss, react, vue, jade, jest, vite) extend this matrix.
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
	case "gohtml":
	default:
		return fmt.Errorf("frontend: unsupported templating %q (supported: gohtml)", o.Templating)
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
}

// TemplateData feeds the shared init/frontend templates.
type TemplateData struct {
	ModulePath string
	BinaryName string
	Name       string
	FrontendTS bool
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
	cmd.Flags().StringVar(&opts.Templating, "templating", opts.Templating, "view engine: gohtml")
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

// Generate writes the frontend scaffolding into opts.Dir and wires the View
// provider when app/boot.go exposes the providers marker.
func Generate(ctx context.Context, svc renderer, opts Options, data TemplateData) error {
	if err := opts.Validate(); err != nil {
		return err
	}

	data.FrontendTS = opts.TS

	gopts := generator.Options{Force: opts.Force}

	for _, spec := range FileSpecs(opts) {
		if _, err := svc.RenderFile(ctx, spec.Template, spec.Target, data, gopts); err != nil {
			return err
		}
	}

	if err := AppendGitignore(opts.Dir, opts.TS, gopts); err != nil {
		return err
	}

	boot := filepath.Join(opts.Dir, "app", "boot.go")
	if _, err := os.Stat(boot); err == nil {
		if _, err := svc.WireMarker(boot, "// hex:providers", "provider.View(),", "registered web view provider", gopts); err != nil {
			return err
		}
	}

	return nil
}

// gitignoreEntries are the frontend build and install outputs
// AppendGitignore adds to .gitignore. They match what `hex init --frontend`
// uses, split by variant: the no-build JS variant's public/js/app.js is
// hand-written source, so only Tailwind's output and the installed dependencies
// are ignored, while the TS variant's public/js files are Vite build output.
func gitignoreEntries(ts bool) []string {
	entries := []string{
		"node_modules/",
		"pnpm-debug.log",
		"npm-debug.log",
		"yarn-error.log",
		"public/css/app.css",
	}

	if ts {
		entries = append(entries, "public/js/app.js", "public/js/manifest.json")
	}

	return append(entries, "public/vendor/")
}

// AppendGitignore adds the frontend build and install outputs missing from
// dir/.gitignore, creating the file when absent. Appending is idempotent and
// never refuses an existing .gitignore: `hex make frontend` runs against a
// project `hex init` already gave one, and the files it just wrote must stay
// trackable. opts.DryRun suppresses the write; Force is irrelevant here because
// the merge preserves every existing line.
func AppendGitignore(dir string, ts bool, opts generator.Options) error {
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

	for _, e := range gitignoreEntries(ts) {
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
// Shared with hex init --frontend so both generators emit the same set.
func FileSpecs(opts Options) []FileSpec {
	const base = "templates/init/frontend"

	dir := opts.Dir

	specs := []FileSpec{
		{base + "/package.json.tmpl", filepath.Join(dir, "package.json")},
		{base + "/biome.json.tmpl", filepath.Join(dir, "biome.json")},
		{base + "/vitest.config.js.tmpl", filepath.Join(dir, "vitest.config.js")},
		{base + "/resources_css_app.css.tmpl", filepath.Join(dir, "resources", "css", "app.css")},
		{base + "/web_views_layouts_main.gotmpl.tmpl", filepath.Join(dir, "web", "views", "layouts", "main.gotmpl")},
		{base + "/web_views_pages_home.gotmpl.tmpl", filepath.Join(dir, "web", "views", "pages", "home.gotmpl")},
		{base + "/web_views_embed.go.tmpl", filepath.Join(dir, "web", "views", "views.go")},
		{base + "/provider_view.go.tmpl", filepath.Join(dir, "app", "provider", "view.go")},
		{base + "/controller_home.go.tmpl", filepath.Join(dir, "app", "controller", "home.go")},
		{base + "/public_gitkeep.tmpl", filepath.Join(dir, "public", ".gitkeep")},
	}

	if opts.TS {
		specs = append(specs,
			FileSpec{base + "/tsconfig.json.tmpl", filepath.Join(dir, "tsconfig.json")},
			FileSpec{base + "/vite.config.js.tmpl", filepath.Join(dir, "vite.config.js")},
			FileSpec{base + "/resources_js_app.ts.tmpl", filepath.Join(dir, "resources", "js", "app.ts")},
		)
	} else {
		specs = append(specs,
			FileSpec{base + "/public_js_app.js.tmpl", filepath.Join(dir, "public", "js", "app.js")},
		)
	}

	return specs
}
