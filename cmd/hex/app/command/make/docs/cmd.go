// Package docs implements `hex make docs`: emit a consumer application's
// collocated documentation source (docs/wiki with content, theme, resources,
// and the Vite frontend config) and wire the docs artifact workflow into the
// project.
//
// The scaffolding is a starter, not a copy of hex's own documentation: one
// page, a minimal theme with a template per page kind, and a Vite build that
// writes straight into dist/wiki/assets. `hex gen docs` renders the source into
// the complete dist/wiki artifact. Templates live under the embedfs
// templates/docs tree.
package docs

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/jordanbrauer/hex"
	"github.com/jordanbrauer/hex/cmd/hex/domain/generator"
)

//go:embed long.md
var longFile string

//go:embed example.sh
var exampleFile string

var (
	long    = strings.TrimRight(longFile, "\n")
	example = strings.TrimRight(exampleFile, "\n")
)

// TemplateData feeds the docs templates.
type TemplateData struct {
	// Name is the project name, used for the frontend package and theme
	// names (e.g. "myapp").
	Name string

	// Title is the human-readable site title written to site.toml (e.g.
	// "My App").
	Title string
}

// renderer is the subset of *generator.Service this command uses.
type renderer interface {
	RenderFile(ctx context.Context, templatePath, target string, data any, opts generator.Options) (generator.Action, error)
	Copy(ctx context.Context, templatePath, target string, opts generator.Options) (generator.Action, error)
}

// New builds `hex make docs`.
func New(app *hex.App) *cobra.Command {
	var (
		title string
		flags generator.Flags
	)

	cmd := &cobra.Command{
		Use:     "docs",
		Short:   "Add a documentation site source tree (docs/wiki) and its build recipes",
		Long:    long,
		Example: example,
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			root, modulePath, err := generator.ProjectRoot()
			if err != nil {
				return err
			}

			opts, err := flags.Options()
			if err != nil {
				return err
			}

			svc, err := generator.Resolve(app)
			if err != nil {
				return err
			}

			data := TemplateDataFor(root, modulePath, title)

			actions, err := Generate(cmd.Context(), svc, root, data, opts)
			if err != nil {
				return err
			}

			return generator.Report(cmd.OutOrStdout(), actions, opts.DryRun, flags.Format)
		},
	}

	cmd.Flags().StringVar(&title, "title", "", "site title (default: the module name, humanized)")
	generator.AddFlags(cmd, &flags)

	return cmd
}

// TemplateDataFor resolves the project name from the module path (falling back
// to the root directory name) and the site title from an explicit override or
// the humanized name.
func TemplateDataFor(root, modulePath, title string) TemplateData {
	name := moduleName(modulePath)
	if name == "" {
		name = filepath.Base(filepath.Clean(root))
	}

	if name == "." || name == string(filepath.Separator) || name == "" {
		name = "app"
	}

	if title == "" {
		title = humanize(name)
	}

	return TemplateData{Name: name, Title: title}
}

// moduleName returns the last segment of a module path, ignoring a major
// version suffix such as "v2".
func moduleName(modulePath string) string {
	name := path.Base(modulePath)
	if len(name) > 1 && name[0] == 'v' && strings.Trim(name[1:], "0123456789") == "" {
		return path.Base(path.Dir(modulePath))
	}

	return name
}

// humanize turns a project directory name into a display title: separators
// become spaces and each word is capitalized.
func humanize(name string) string {
	words := strings.FieldsFunc(name, func(r rune) bool {
		return r == '-' || r == '_' || r == '.' || r == ' '
	})

	for i, word := range words {
		r, size := utf8.DecodeRuneInString(word)
		words[i] = string(unicode.ToUpper(r)) + word[size:]
	}

	return strings.Join(words, " ")
}

// validateQuoted rejects a value the scaffold writes into a quoted TOML, JSON,
// or YAML string when it carries characters that would need escaping there.
// Escaping the same value in three template dialects is not worth it; the
// command refuses the characters that would need it.
func validateQuoted(field, value string) error {
	if strings.ContainsAny(value, "\"\\") || strings.IndexFunc(value, unicode.IsControl) >= 0 {
		return fmt.Errorf("docs: invalid %s %q: quotes, backslashes, and control characters cannot be written to the scaffold's TOML, JSON, or YAML files", field, value)
	}

	return nil
}

// Generate writes the docs source tree into root and wires the artifact
// workflow. Files are refused before anything is written when a target already
// exists and Force is unset, so a run never leaves a partial scaffold.
func Generate(ctx context.Context, svc renderer, root string, data TemplateData, opts generator.Options) ([]generator.Action, error) {
	if err := validateQuoted("site title", data.Title); err != nil {
		return nil, err
	}

	if err := validateQuoted("project name", data.Name); err != nil {
		return nil, err
	}

	specs := FileSpecs(root)

	if !opts.DryRun {
		if err := preflightTargets(specs, opts.Force); err != nil {
			return nil, err
		}
	}

	if err := preflightJustfile(root); err != nil {
		return nil, err
	}

	actions := make([]generator.Action, 0, len(specs)+2)

	for _, spec := range specs {
		var (
			act generator.Action
			err error
		)

		if spec.Raw {
			act, err = svc.Copy(ctx, spec.Template, spec.Target, opts)
		} else {
			act, err = svc.RenderFile(ctx, spec.Template, spec.Target, data, opts)
		}

		if err != nil {
			return actions, err
		}

		actions = append(actions, act)
	}

	just, err := AppendJustfile(root, opts)
	if err != nil {
		return actions, err
	}

	if just != nil {
		actions = append(actions, *just)
	}

	ignore, err := AppendGitignore(root, opts)
	if err != nil {
		return actions, err
	}

	if ignore != nil {
		actions = append(actions, *ignore)
	}

	return actions, nil
}

// preflightTargets refuses an existing target before the first write unless
// force is set.
func preflightTargets(specs []FileSpec, force bool) error {
	if force {
		return nil
	}

	for _, spec := range specs {
		if _, err := os.Stat(spec.Target); err == nil {
			return fmt.Errorf("docs: refusing to overwrite %s (use --force)", spec.Target)
		}
	}

	return nil
}

// FileSpec maps one template to one target path. Raw marks a scaffold asset
// that is itself a template for another engine (the site theme's
// html/template pages) and must be copied verbatim instead of rendered.
type FileSpec struct {
	Template string
	Target   string
	Raw      bool
}

// FileSpecs lists the docs template→target jobs: one starter page, the theme
// (tokens plus one template per page kind), the Vite frontend, and a README.
// Nothing from hex's own docs source or theme is included.
func FileSpecs(root string) []FileSpec {
	const base = "templates/docs"

	wiki := filepath.Join(root, "docs", "wiki")
	theme := filepath.Join(wiki, "theme")
	templates := filepath.Join(theme, "templates")
	partials := filepath.Join(templates, "partials")

	return []FileSpec{
		{Template: base + "/site.toml.tmpl", Target: filepath.Join(wiki, "content", "site.toml")},
		{Template: base + "/content_start_overview.md.tmpl", Target: filepath.Join(wiki, "content", "start", "overview.md")},
		{Template: base + "/theme_theme.toml.tmpl", Target: filepath.Join(theme, "theme.toml")},
		{Template: base + "/theme_templates_index.html.tmpl", Target: filepath.Join(templates, "index.html"), Raw: true},
		{Template: base + "/theme_templates_entry.html.tmpl", Target: filepath.Join(templates, "entry.html"), Raw: true},
		{Template: base + "/theme_templates_section.html.tmpl", Target: filepath.Join(templates, "section.html"), Raw: true},
		{Template: base + "/theme_templates_tag.html.tmpl", Target: filepath.Join(templates, "tag.html"), Raw: true},
		{Template: base + "/theme_templates_tags.html.tmpl", Target: filepath.Join(templates, "tags.html"), Raw: true},
		{Template: base + "/theme_templates_lexicon.html.tmpl", Target: filepath.Join(templates, "lexicon.html"), Raw: true},
		{Template: base + "/theme_templates_search.html.tmpl", Target: filepath.Join(templates, "search.html"), Raw: true},
		{Template: base + "/theme_templates_stats.html.tmpl", Target: filepath.Join(templates, "stats.html"), Raw: true},
		{Template: base + "/theme_templates_notfound.html.tmpl", Target: filepath.Join(templates, "notfound.html"), Raw: true},
		{Template: base + "/theme_templates_partials_header.html.tmpl", Target: filepath.Join(partials, "header.html"), Raw: true},
		{Template: base + "/theme_templates_partials_footer.html.tmpl", Target: filepath.Join(partials, "footer.html"), Raw: true},
		{Template: base + "/resources_css_app.css.tmpl", Target: filepath.Join(wiki, "resources", "css", "app.css")},
		{Template: base + "/resources_js_app.js.tmpl", Target: filepath.Join(wiki, "resources", "js", "app.js")},
		{Template: base + "/package.json.tmpl", Target: filepath.Join(wiki, "package.json")},
		{Template: base + "/vite.config.js.tmpl", Target: filepath.Join(wiki, "vite.config.js")},
		{Template: base + "/README.md.tmpl", Target: filepath.Join(wiki, "README.md")},
	}
}

// justfileMarker identifies the managed recipe block. A project that already
// carries it is never given a second copy, even after the recipes are edited.
const justfileMarker = "# hex:docs recipes"

// docsRecipeNames are the recipes the managed block defines. A project that
// already defines one of them gets an error instead of a duplicate definition
// that would make the whole justfile unparseable.
func docsRecipeNames() []string {
	return []string{"docs-install", "docs-fe", "docs-build", "docs-serve"}
}

// docsRecipes is the managed justfile block appended at the end of the
// project's justfile. The recipes wrap commands a human would otherwise run by
// hand: install the frontend, build it into the artifact, render the artifact,
// and preview it.
const docsRecipes = justfileMarker + ` - added once by ` + "`hex make docs`" + `.
# Edit the recipes freely; delete the whole block to let the generator add it again.

# Install the docs frontend dependencies (writes docs/wiki/pnpm-lock.yaml).
docs-install:
    cd docs/wiki && pnpm install

# Build the docs frontend into dist/wiki/assets.
docs-fe:
    cd docs/wiki && pnpm exec vite build

# Build the documentation artifact into dist/wiki.
docs-build: docs-fe
    hex gen docs

# Serve the documentation site with a live preview on :8080.
docs-serve:
    hex gen docs --serve --dev
`

// preflightJustfile rejects a justfile that would become unparseable before
// any docs file is written. A project without a justfile, or one that already
// carries the managed block, is fine.
func preflightJustfile(dir string) error {
	file := filepath.Join(dir, "justfile")

	current, err := os.ReadFile(file) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil //nolint:nilerr // no justfile: nothing to wire
		}

		return fmt.Errorf("read %s: %w", file, err)
	}

	return justfileConflict(file, string(current))
}

// justfileConflict reports a recipe the managed block would redefine.
func justfileConflict(file, current string) error {
	if strings.Contains(current, justfileMarker) {
		return nil
	}

	for _, name := range docsRecipeNames() {
		if recipeDefined(current, name) {
			return fmt.Errorf("docs: %s already defines the %q recipe; rename or remove it before wiring the docs recipes", file, name)
		}
	}

	return nil
}

// recipeDefined reports whether a justfile defines name as a recipe. The scan
// is line-based: after trimming indentation and a quiet marker, the line must
// start with the name as a whole token, and the first colon must not be the
// `:=` of a variable assignment. That covers plain, quiet (`@name:`), and
// parameterized (`name param="x":`) recipe headers; a recipe imported from
// another justfile is out of scope and reported by `just` itself.
func recipeDefined(justfile, name string) bool {
	for _, line := range strings.Split(justfile, "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "@")
		if !strings.HasPrefix(line, name) {
			continue
		}

		rest := line[len(name):]
		if rest == "" || (rest[0] != ':' && rest[0] != ' ' && rest[0] != '\t') {
			continue
		}

		colon := strings.IndexByte(rest, ':')
		if colon < 0 {
			continue
		}

		// `name := value` is a variable assignment, not a recipe header.
		if colon+1 < len(rest) && rest[colon+1] == '=' {
			continue
		}

		return true
	}

	return false
}

// AppendJustfile appends the managed docs recipe block to dir/justfile when
// the file exists and does not already carry the marker. A project without a
// justfile is left alone: the files still make sense, and there is no task
// runner to wire into.
func AppendJustfile(dir string, opts generator.Options) (*generator.Action, error) {
	file := filepath.Join(dir, "justfile")

	current, err := os.ReadFile(file) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil //nolint:nilerr // no justfile: nothing to wire
		}

		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	if err := justfileConflict(file, string(current)); err != nil {
		return nil, err
	}

	if strings.Contains(string(current), justfileMarker) {
		return &generator.Action{Kind: "skip", Path: file, Detail: "already wired"}, nil
	}

	content := strings.TrimRight(string(current), "\n")
	if content != "" {
		content += "\n\n"
	}

	content += docsRecipes

	if opts.DryRun {
		return &generator.Action{Kind: "wire", Path: file, Detail: "added docs recipes"}, nil
	}

	if err := os.WriteFile(file, []byte(content), 0o644); err != nil { //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
		return nil, fmt.Errorf("write %s: %w", file, err)
	}

	return &generator.Action{Kind: "wire", Path: file, Detail: "added docs recipes"}, nil
}

// gitignoreEntries are the docs frontend's install and build outputs. dist/ is
// shared by the app frontend, goreleaser, and the docs artifact, so one ignore
// line covers every variant.
func gitignoreEntries() []string {
	return []string{
		"node_modules/",
		"pnpm-debug.log",
		"/dist/",
	}
}

// AppendGitignore adds the docs install and build outputs missing from
// dir/.gitignore, creating the file when absent. Appending is idempotent and
// never refuses an existing .gitignore; a line that is already there is kept
// as is. opts.DryRun suppresses the write.
func AppendGitignore(dir string, opts generator.Options) (*generator.Action, error) {
	file := filepath.Join(dir, ".gitignore")

	current, err := os.ReadFile(file) //nolint:gosec // G304: path is inside the project directory being generated
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("read %s: %w", file, err)
	}

	have := map[string]bool{}
	for _, line := range strings.Split(string(current), "\n") {
		have[strings.TrimSpace(line)] = true
	}

	var missing []string

	for _, entry := range gitignoreEntries() {
		if !have[entry] {
			missing = append(missing, entry)
		}
	}

	if len(missing) == 0 {
		return nil, nil
	}

	content := strings.TrimRight(string(current), "\n")
	if content != "" {
		content += "\n\n"
	}

	content += "# Documentation frontend install and build output — generated, never committed\n"
	content += strings.Join(missing, "\n") + "\n"

	if opts.DryRun {
		return &generator.Action{Kind: "wire", Path: file, Detail: "added " + strings.Join(missing, ", ")}, nil
	}

	if err := os.WriteFile(file, []byte(content), 0o644); err != nil { //nolint:gosec // G306: scaffolded sources are user-editable; 0644 is the intended mode
		return nil, fmt.Errorf("write %s: %w", file, err)
	}

	return &generator.Action{Kind: "wire", Path: file, Detail: "added " + strings.Join(missing, ", ")}, nil
}
