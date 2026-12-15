// Package view renders Go html/template files for hex web apps.
//
// The Engine loads *.gotmpl templates from an fs.FS (typically an
// //go:embed of web/views/) at construction and exposes:
//
//   - Render — full-page rendering, satisfies echo.Renderer so
//     handlers can call c.Render(200, "pages/home", data).
//   - Partial — renders a named {{ define }} block only, suited to
//     HTMX responses that swap fragments instead of full pages.
//
// Templates use standard html/template syntax, so layouts and
// partials compose via {{ template "name" . }}. hex ships no
// additional syntax or helpers — consumers add funcs via WithFuncs.
package view

import (
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/labstack/echo/v5"
)

// Preprocessor converts arbitrary template source (e.g. Jade/Pug,
// Markdown) to html/template-compatible source before the Engine
// parses it. name is the template's path relative to the view root
// (useful for error messages); source is the raw file contents.
//
// Return the html/template string plus any error. A nil error with
// an empty string is treated as "skip this template".
type Preprocessor func(name string, source []byte) (string, error)

// Engine holds a parsed template set + optional per-render helpers.
type Engine struct {
	tmpl *template.Template
	fsys fs.FS
	dir  string
	exts map[string]Preprocessor
}

// Option configures a new Engine.
type Option func(*config)

type config struct {
	funcs template.FuncMap
	exts  map[string]Preprocessor
	dir   string
}

// WithFuncs registers template funcs available in every template. Calls
// accumulate: a later call overrides an earlier func with the same name, and
// funcs from earlier calls stay registered. That is what lets a provider
// inject its own funcs (view/provider adds asset()) without a consumer's
// WithFuncs silently dropping them.
func WithFuncs(funcs template.FuncMap) Option {
	return func(c *config) {
		if len(funcs) == 0 {
			return
		}

		if c.funcs == nil {
			c.funcs = template.FuncMap{}
		}

		for name, fn := range funcs {
			c.funcs[name] = fn
		}
	}
}

// WithExtension registers a template file extension. Files ending
// with ext are loaded and parsed as plain html/template source.
// Call multiple times to accept several extensions; call
// WithPreprocessor instead for extensions that need translation
// (Jade/Pug, Markdown, ...).
//
// The default engine accepts ".gotmpl" only.
func WithExtension(ext string) Option {
	return func(c *config) {
		if ext == "" {
			return
		}

		if c.exts == nil {
			c.exts = map[string]Preprocessor{}
		}

		c.exts[ext] = nil // no preprocessor — raw html/template
	}
}

// WithPreprocessor registers a Preprocessor for files matching ext.
// The preprocessor's output is fed to html/template. Useful for:
//
//   - Jade/Pug (github.com/Joker/jade) via hex/view/jade
//   - Markdown via any markdown-to-html transformer
//   - Mustache-like DSLs that need translation
//
// Multiple extensions with different preprocessors can coexist —
// call WithPreprocessor once per extension.
func WithPreprocessor(ext string, fn Preprocessor) Option {
	return func(c *config) {
		if ext == "" || fn == nil {
			return
		}

		if c.exts == nil {
			c.exts = map[string]Preprocessor{}
		}

		c.exts[ext] = fn
	}
}

// WithDir sets the subdirectory within the FS to scan. Defaults to the
// root of the FS.
func WithDir(dir string) Option {
	return func(c *config) { c.dir = dir }
}

// New parses every template file under the given FS matching the
// configured extension. Templates are named by their path relative to
// the scan root, minus the extension. So a file at
// `web/views/pages/home.gotmpl` (with fsys rooted at `web/views/`)
// registers as `pages/home`.
func New(fsys fs.FS, opts ...Option) (*Engine, error) {
	cfg := config{}
	for _, opt := range opts {
		opt(&cfg)
	}

	// Default extension: .gotmpl (raw html/template). Users who
	// only register a different extension get just that; to keep
	// .gotmpl alongside another, call WithExtension(".gotmpl")
	// explicitly alongside your WithPreprocessor(...).
	if len(cfg.exts) == 0 {
		cfg.exts = map[string]Preprocessor{".gotmpl": nil}
	}

	if fsys == nil {
		return nil, errors.New("view: fs.FS is nil")
	}

	scanDir := cfg.dir
	if scanDir == "" {
		scanDir = "."
	}

	root := template.New("")
	if cfg.funcs != nil {
		root = root.Funcs(cfg.funcs)
	}

	if err := parseTemplates(fsys, scanDir, root, cfg.exts); err != nil {
		return nil, err
	}

	return &Engine{
		tmpl: root,
		fsys: fsys,
		dir:  scanDir,
		exts: cfg.exts,
	}, nil
}

// parseTemplates walks fsys under scanDir and parses every matching template
// into root. A scan root that does not exist is not an error: it yields an
// engine with no templates.
func parseTemplates(fsys fs.FS, scanDir string, root *template.Template, exts map[string]Preprocessor) error {
	err := fs.WalkDir(fsys, scanDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			return nil
		}

		return parseTemplateFile(fsys, scanDir, root, exts, p)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// parseTemplateFile parses one template file into root, running its
// preprocessor when the extension has one. A preprocessor that returns an
// empty string skips the file; templates are named by their path relative to
// the scan root, minus the extension.
func parseTemplateFile(fsys fs.FS, scanDir string, root *template.Template, exts map[string]Preprocessor, p string) error {
	ext, preprocessor, ok := matchExtension(p, exts)
	if !ok {
		return nil
	}

	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return fmt.Errorf("view: read %s: %w", p, err)
	}

	rel := strings.TrimPrefix(p, scanDir)
	rel = strings.TrimPrefix(rel, "/")

	name := strings.TrimSuffix(rel, ext)

	source := string(data)

	if preprocessor != nil {
		converted, ppErr := preprocessor(name, data)
		if ppErr != nil {
			return fmt.Errorf("view: preprocess %s: %w", p, ppErr)
		}

		if converted == "" {
			return nil
		}

		source = converted
	}

	if _, parseErr := root.New(name).Parse(source); parseErr != nil {
		return fmt.Errorf("view: parse %s: %w", p, parseErr)
	}

	return nil
}

// matchExtension picks the longest matching extension from exts for
// path p and returns it along with its preprocessor. Longest-match
// so ".html.jade" beats ".jade" when both are registered.
func matchExtension(p string, exts map[string]Preprocessor) (string, Preprocessor, bool) {
	var (
		best string
		fn   Preprocessor
	)

	for ext, pp := range exts {
		if strings.HasSuffix(p, ext) && len(ext) > len(best) {
			best = ext
			fn = pp
		}
	}

	return best, fn, best != ""
}

// Render implements echo.Renderer. Consumers call:
//
//	return c.Render(http.StatusOK, "pages/home", data)
//
// The template name is the file path relative to the view root,
// without extension.
func (e *Engine) Render(_ *echo.Context, w io.Writer, name string, data any) error {
	if e == nil || e.tmpl == nil {
		return errors.New("view: engine not initialised")
	}

	t := e.tmpl.Lookup(name)
	if t == nil {
		return fmt.Errorf("view: no template %q (loaded: %s)", name, e.Names())
	}

	return t.Execute(w, data)
}

// Partial renders a named {{ define }} block, suitable for HTMX
// responses that return an HTML fragment. Unlike Render, Partial
// does not require the block to be a top-level template file — any
// {{ define "block-name" }} inside the loaded set works.
func (e *Engine) Partial(w io.Writer, block string, data any) error {
	if e == nil || e.tmpl == nil {
		return errors.New("view: engine not initialised")
	}

	t := e.tmpl.Lookup(block)
	if t == nil {
		return fmt.Errorf("view: no block %q", block)
	}

	return t.Execute(w, data)
}

// Names returns the loaded template names, comma-joined in unspecified
// (map-iteration) order, for error messages and debugging. Sort it
// yourself when you need a stable order.
func (e *Engine) Names() string {
	if e == nil || e.tmpl == nil {
		return "(none)"
	}

	names := make([]string, 0)
	for _, t := range e.tmpl.Templates() {
		if n := t.Name(); n != "" && n != e.tmpl.Name() {
			names = append(names, n)
		}
	}

	return strings.Join(names, ", ")
}

// Lookup returns the underlying *template.Template for name. Nil when
// not found. Exposed for consumers who need to hold onto a specific
// template (e.g. for tests or lower-level rendering).
func (e *Engine) Lookup(name string) *template.Template {
	if e == nil || e.tmpl == nil {
		return nil
	}

	return e.tmpl.Lookup(name)
}

// Silence unused import when the ext helper is inlined by the
// compiler.
var _ = path.Join
