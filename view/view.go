// Package view renders Go html/template files and Markdown pages for hex web
// apps. It also owns the shared page model, strict frontmatter parser, and
// goldmark builder used by the content facade and the docs profile.
//
// The Engine loads *.gotmpl templates and first-class *.md pages from an
// fs.FS (typically an //go:embed of web/views/) at construction and exposes:
//
//   - Render — full-page rendering, satisfies echo.Renderer so handlers can
//     call c.Render(200, "pages/home", data).
//   - Partial — renders a named {{ define }} block only, suited to HTMX
//     responses that swap fragments instead of full pages.
//
// Templates use standard html/template syntax, so layouts and partials compose
// via {{ template "name" . }}. hex ships no additional syntax or helpers —
// consumers add funcs via WithFuncs, and optional directory scopes via
// WithScopes and ScopeTree. A ScopeTree supplies per-directory funcs and data
// defaults that inherit to descendants, shadow parent names in child scopes,
// and stay isolated between siblings; Render and Partial select the scope from
// the template's path, and Pug include/extends are compile-time inlining that
// uses the caller's scope. A view with no child scopes keeps the original
// single template-set behavior. Markdown pages are content by default:
// literal {{ stays literal and template actions require the explicit
// WithMarkdownTemplates opt-in.
//
// The Loader provides a two-phase Scan/Render seam over an fs.FS of Markdown
// pages, yielding Page values with untyped frontmatter metadata, rendered
// HTML, plaintext, and table-of-contents headings.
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

// Engine holds the parsed template sets + optional per-render helpers.
type Engine struct {
	tmpl         *template.Template
	fsys         fs.FS
	dir          string
	exts         map[string]Preprocessor
	pages        map[string]string
	scopes       *engineScopes
	requestFuncs func(*echo.Context) template.FuncMap
	pinnedFuncs  map[string]bool
}

// Option configures a new Engine.
type Option func(*config)

type config struct {
	funcs             template.FuncMap
	exts              map[string]Preprocessor
	dir               string
	markdown          Markdown
	markdownSet       bool
	markdownTemplates bool
	scopes            *ScopeTree
	requestFuncs      func(*echo.Context) template.FuncMap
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

// WithRequestFuncs registers template functions resolved for each render from
// the active *echo.Context. The factory is called with a nil context at
// construction time to establish function names and signatures for template
// parsing, then called with the render's Echo context on every Render. Each
// render executes against a cloned template set, so request-scoped funcs stay
// isolated across concurrent requests; templates that never call them behave
// unchanged. The factory must return funcs with the same signatures for nil
// and real contexts so html/template's contextual escaping analysis stays
// accurate.
func WithRequestFuncs(fn func(*echo.Context) template.FuncMap) Option {
	return func(c *config) { c.requestFuncs = fn }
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
//   - Jade/Pug (github.com/jordanbrauer/jade) via hex/view/jade
//   - Markdown via any markdown-to-html transformer
//   - Mustache-like DSLs that need translation
//
// Multiple extensions with different preprocessors can coexist —
// call WithPreprocessor once per extension. Registering ".md" explicitly
// replaces first-class Markdown page handling; the legacy
// view/md.Preprocess adapter keeps evaluating {{ ... }} actions.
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

// WithScopes attaches a directory scope tree to the engine. Scope entries are
// relative to the template scan root, inherited by descendant directories,
// and shadowed by child scopes. A nil tree keeps the single root-scope
// behavior.
func WithScopes(scopes *ScopeTree) Option {
	return func(c *config) { c.scopes = scopes }
}

// WithMarkdown configures the shared goldmark pipeline used by first-class
// .md pages. Without it the engine uses DefaultMarkdown. Callers opting into
// raw HTML or heading attributes start from DefaultMarkdown and set Unsafe or
// WithAttribute.
func WithMarkdown(md Markdown) Option {
	return func(c *config) {
		c.markdown = md
		c.markdownSet = true
	}
}

// WithMarkdownTemplates makes first-class .md pages parse their post-Markdown
// HTML as html/template source, so {{ ... }} is an action evaluated at render
// time. It is off by default: Markdown pages are content, literal {{ remains
// literal, and frontmatter is stripped. On an opted-in page, escape literal
// braces with normal html/template syntax. The opt-in is engine-wide, never
// path-specific; the docs profile never opts in.
func WithMarkdownTemplates() Option {
	return func(c *config) { c.markdownTemplates = true }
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

	if !cfg.markdownSet {
		cfg.markdown = DefaultMarkdown()
	}

	pinnedFuncs := installRequestFuncs(&cfg)

	scanDir := cfg.dir
	if scanDir == "" {
		scanDir = "."
	}

	scopes, pages, err := buildEngineScopes(fsys, scanDir, cfg)
	if err != nil {
		return nil, err
	}

	return &Engine{
		tmpl:         scopes.root.tmpl,
		fsys:         fsys,
		dir:          scanDir,
		exts:         cfg.exts,
		pages:        pages,
		scopes:       scopes,
		requestFuncs: cfg.requestFuncs,
		pinnedFuncs:  pinnedFuncs,
	}, nil
}

// installRequestFuncs registers the parse-time signatures for request-scoped
// funcs and reports which names a consumer already pinned through WithFuncs so
// render-time resolution leaves those overrides in place.
func installRequestFuncs(cfg *config) map[string]bool {
	if cfg.requestFuncs == nil {
		return nil
	}

	funcs := cfg.requestFuncs(nil)
	if len(funcs) == 0 {
		return nil
	}

	if cfg.funcs == nil {
		cfg.funcs = template.FuncMap{}
	}

	var pinned map[string]bool

	for name, fn := range funcs {
		if _, exists := cfg.funcs[name]; exists {
			if pinned == nil {
				pinned = map[string]bool{}
			}

			pinned[name] = true

			continue
		}

		cfg.funcs[name] = fn
	}

	return pinned
}

// templateName returns the path relative to the scan root, minus ext.
func templateName(p, scanDir, ext string) string {
	rel := strings.TrimPrefix(p, scanDir)
	rel = strings.TrimPrefix(rel, "/")

	return strings.TrimSuffix(rel, ext)
}

// markdownExtension reports whether p is a Markdown page and returns its
// extension as spelled in the path.
func markdownExtension(p string) (string, bool) {
	ext := path.Ext(p)
	if !strings.EqualFold(ext, ".md") {
		return "", false
	}

	return ext, true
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
func (e *Engine) Render(ctx *echo.Context, w io.Writer, name string, data any) error {
	if e == nil || e.tmpl == nil {
		return errors.New("view: engine not initialised")
	}

	br := e.scopes.branchForName(name)
	if br != nil && br.tmpl != nil {
		tmplSet, err := e.renderTemplateSet(ctx, br.tmpl)
		if err != nil {
			return err
		}

		if t := tmplSet.Lookup(name); t != nil {
			return t.Execute(w, mergeScopeData(br.data, data))
		}
	}

	if html, ok := e.pages[name]; ok {
		_, err := io.WriteString(w, html)
		return err
	}

	return fmt.Errorf("view: no template %q (loaded: %s)", name, e.Names())
}

// Partial renders a named {{ define }} block, suitable for HTMX
// responses that return an HTML fragment. Unlike Render, Partial
// does not require the block to be a top-level template file — any
// {{ define "block-name" }} inside the loaded set works.
func (e *Engine) Partial(w io.Writer, block string, data any) error {
	if e == nil || e.tmpl == nil {
		return errors.New("view: engine not initialised")
	}

	br := e.scopes.branchForName(block)
	if br == nil || br.tmpl == nil {
		return fmt.Errorf("view: no block %q", block)
	}

	tmplSet, err := e.renderTemplateSet(nil, br.tmpl)
	if err != nil {
		return err
	}

	t := tmplSet.Lookup(block)
	if t == nil {
		return fmt.Errorf("view: no block %q", block)
	}

	return t.Execute(w, mergeScopeData(br.data, data))
}

// renderTemplateSet returns the template set to execute for one render. When
// request-scoped funcs are configured it clones the pristine parsed set and
// overrides their definitions with the funcs resolved for ctx, keeping
// concurrent renders isolated and the parsed root unexecuted.
func (e *Engine) renderTemplateSet(ctx *echo.Context, root *template.Template) (*template.Template, error) {
	if root == nil || e.requestFuncs == nil {
		return root, nil
	}

	cloned, err := root.Clone()
	if err != nil {
		return nil, fmt.Errorf("view: clone template set: %w", err)
	}

	if funcs := e.requestFuncs(ctx); len(funcs) > 0 {
		filtered := make(template.FuncMap, len(funcs))

		for name, fn := range funcs {
			if !e.pinnedFuncs[name] {
				filtered[name] = fn
			}
		}

		if len(filtered) > 0 {
			cloned.Funcs(filtered)
		}
	}

	return cloned, nil
}

// Names returns the loaded template names, comma-joined in unspecified
// (map-iteration) order, for error messages and debugging. Sort it
// yourself when you need a stable order.
func (e *Engine) Names() string {
	if e == nil || e.tmpl == nil {
		return "(none)"
	}

	names := make([]string, 0)
	seen := map[string]bool{}

	if e.scopes != nil {
		for name := range e.scopes.owners {
			if name != "" && !seen[name] {
				names = append(names, name)
				seen[name] = true
			}
		}
	}

	for _, t := range e.tmpl.Templates() {
		if n := t.Name(); n != "" && n != e.tmpl.Name() && !seen[n] {
			names = append(names, n)
			seen[n] = true
		}
	}

	for name := range e.pages {
		if !seen[name] {
			names = append(names, name)
		}
	}

	return strings.Join(names, ", ")
}

// Lookup returns the underlying *template.Template for name. Nil when not
// found. Native Markdown content pages are not html/template sources unless
// WithMarkdownTemplates was enabled, so Lookup returns nil for them; use
// Render to emit them.
func (e *Engine) Lookup(name string) *template.Template {
	if e == nil || e.tmpl == nil {
		return nil
	}

	br := e.scopes.branchForName(name)
	if br == nil || br.tmpl == nil {
		return nil
	}

	return br.tmpl.Lookup(name)
}
