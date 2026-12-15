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
// consumers add funcs via WithFuncs. Markdown pages are content by default:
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
	"github.com/yuin/goldmark"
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
	tmpl  *template.Template
	fsys  fs.FS
	dir   string
	exts  map[string]Preprocessor
	pages map[string]string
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

	scanDir := cfg.dir
	if scanDir == "" {
		scanDir = "."
	}

	root := template.New("")
	if cfg.funcs != nil {
		root = root.Funcs(cfg.funcs)
	}

	pages := map[string]string{}
	if err := parseTemplates(fsys, scanDir, root, cfg, cfg.markdown.Build(), pages); err != nil {
		return nil, err
	}

	return &Engine{
		tmpl:  root,
		fsys:  fsys,
		dir:   scanDir,
		exts:  cfg.exts,
		pages: pages,
	}, nil
}

// parseTemplates walks fsys under scanDir and parses every matching template
// and first-class Markdown page into root or pages. A scan root that does not
// exist is not an error: it yields an engine with no pages.
func parseTemplates(fsys fs.FS, scanDir string, root *template.Template, cfg config, md goldmark.Markdown, pages map[string]string) error {
	err := fs.WalkDir(fsys, scanDir, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if d.IsDir() {
			return nil
		}

		return parseTemplateFile(fsys, scanDir, root, cfg, md, pages, p)
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}

// parseTemplateFile parses one template file into root, running its
// preprocessor when the extension has one. A preprocessor that returns an
// empty string skips the file; templates are named by their path relative to
// the scan root, minus the extension. Files without an explicit extension
// registration but ending in .md are first-class Markdown pages.
func parseTemplateFile(fsys fs.FS, scanDir string, root *template.Template, cfg config, md goldmark.Markdown, pages map[string]string, p string) error {
	if ext, preprocessor, ok := matchExtension(p, cfg.exts); ok {
		return parseRegisteredTemplate(fsys, scanDir, root, ext, preprocessor, p)
	}

	if ext, ok := markdownExtension(p); ok {
		return parseMarkdownPage(fsys, scanDir, root, md, cfg.markdownTemplates, pages, ext, p)
	}

	return nil
}

// parseRegisteredTemplate parses a file whose extension was explicitly
// registered as raw html/template source or through a preprocessor.
func parseRegisteredTemplate(fsys fs.FS, scanDir string, root *template.Template, ext string, preprocessor Preprocessor, p string) error {
	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return fmt.Errorf("view: read %s: %w", p, err)
	}

	name := templateName(p, scanDir, ext)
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

// parseMarkdownPage loads one first-class .md page. Frontmatter is parsed
// strictly and stripped, and the body is rendered through the shared Markdown
// builder. By default the result is stored as finished HTML content; with
// markdownTemplates it is parsed as an html/template source instead.
func parseMarkdownPage(fsys fs.FS, scanDir string, root *template.Template, md goldmark.Markdown, markdownTemplates bool, pages map[string]string, ext, p string) error {
	data, err := fs.ReadFile(fsys, p)
	if err != nil {
		return fmt.Errorf("view: read %s: %w", p, err)
	}

	_, _, body, err := ParseFrontmatter(data)
	if err != nil {
		return fmt.Errorf("view: %s: %w", p, err)
	}

	html, _, _, err := renderMarkdownBody(md, p, body)
	if err != nil {
		return err
	}

	name := templateName(p, scanDir, ext)

	if markdownTemplates {
		if _, parseErr := root.New(name).Parse(string(html)); parseErr != nil {
			return fmt.Errorf("view: parse %s: %w", p, parseErr)
		}

		return nil
	}

	pages[name] = string(html)

	return nil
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
func (e *Engine) Render(_ *echo.Context, w io.Writer, name string, data any) error {
	if e == nil || e.tmpl == nil {
		return errors.New("view: engine not initialised")
	}

	if t := e.tmpl.Lookup(name); t != nil {
		return t.Execute(w, data)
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
	seen := map[string]bool{}

	for _, t := range e.tmpl.Templates() {
		if n := t.Name(); n != "" && n != e.tmpl.Name() {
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

	return e.tmpl.Lookup(name)
}
