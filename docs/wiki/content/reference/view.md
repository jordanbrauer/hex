---
title: Views
summary: "The html/template engine and the framework's page pipeline: the Page model and Scan/Render loader, strict YAML frontmatter, shared Markdown defaults, Jade/Pug preprocessors, the template Bundle seam, directory template scopes and Lua/Teal/Fennel template scripts, map-root versus struct data, and the Render/Partial API."
aliases: [view, hex/view, view engine, templates, html/template, gotmpl, layouts, partials, directory scopes, template scopes, markdown pages, markdown templates, frontmatter, page loader, view bundle, jade, pug, htmx fragments, hex/view/md, hex/view/jade]
tags: [reference, templates]
verified_until: 2027-06-08
infobox:
  package: "`hex/view`"
  provider: "`hex/view/provider`"
  subpackages: "`hex/view/md` (compatibility adapter), `hex/view/jade`, `hex/view/lua` (template scripts)"
  related: "[[Lua template scripts]], [[Content]], [[Site rendering and themes]], [[Site hooks]], [[HTTP server]]"
---

# Views

`hex/view` renders server-side HTML from Go's `html/template` and owns the
framework's one page, Markdown, frontmatter, and template-bundle pipeline
(ADR-0028, `docs/adr/0028-unified-view-docs-pipeline.md`). The engine loads
every matching template and first-class `.md` page from an `fs.FS` once at
construction and exposes the result with a small API: `Render` for full pages,
`Partial` for fragments, and `Lookup` for direct access. It implements
`echo.Renderer`, so handlers call `c.Render(status, name, data)` on a server
built by [[HTTP server|hex/web]].

A `.md` file is a first-class content page by default: strict YAML frontmatter
is parsed and stripped, the body renders through the shared goldmark builder,
and literal `{{` stays literal. Template actions inside Markdown require the
engine-wide `WithMarkdownTemplates()` opt-in. `hex/view/jade` transpiles
Jade/Pug to `html/template` source through the same preprocessor seam, and
`hex/view/md` remains a deprecated compatibility adapter over the shared
strict frontmatter parser and safe Markdown defaults; [[Content]] is the
opinion-free compatibility facade over the same page loader. The optional
`hex/view/lua` loader adds server-side Lua, Teal, and Fennel template scripts
beside the templates; see [[Lua template scripts]] for discovery, exports,
scopes, and the function bridge.

hex ships no built-in template syntax, layout resolution rules, or helper
functions. Layouts and partials compose with standard `{{ define }}` and
`{{ template }}`; funcs arrive through `WithFuncs` or directory template
scripts. The vocabulary is exact: a
**template** is one file in the set, a **block** is a `{{ define }}` name, a
**partial** is a block rendered on its own, the **engine** is the parsed
`*template.Template` plus its options, and a **bundle** is the declarative
description `NewBundle` turns into an engine.

## When to use it

- A server-rendered app embeds its `web/views/` directory and hands the
  `embed.FS` to `hex/view/provider`, which installs the engine as the server's
  renderer.
- A handler responds with `c.Render(http.StatusOK, "pages/home", data)`.
- An HTMX endpoint responds with `engine.Partial(w, "partials/row", data)` — or
  a handler renders a block directly, without a page layout.
- Markdown files are pages in an app: `view.New` loads them by default, and
  `view.Loader` scans and renders a whole tree into `Page` values when you need
  frontmatter, HTML, plaintext, and a TOC in one pass.
- A theme or documentation site parses app-supplied templates; `hex/site`
  builds its renderer on this engine through the same bundle seam (see
  [[Site rendering and themes]] for the theme contract and page views).
- A custom file syntax (a DSL, an alternate markdown pipeline) registers a
  `Preprocessor`.
- A view or theme wants server-side view helpers and data defaults without
  writing Go: colocate arbitrary `.lua`, `.tl`, or `.fnl` scripts with the
  templates; [[Template scripts]] walks the workflow and [[Lua template scripts]] is the reference.

Do not use it as a general-purpose templating abstraction for non-HTML output.
It is `html/template`; the automatic contextual escaping is the point. A text
format (SQL, YAML, email bodies) should use `text/template` directly.

## The mental model

`view.New` walks the FS, matches extensions, optionally preprocesses, and parses
everything into **one** template set. Naming is the important part:

```text
web/views/                     FS root = web/views
  layouts/base.gotmpl          → "layouts/base"
  pages/home.gotmpl            → "pages/home"
  partials/greeting.gotmpl     → "partials/greeting"
  docs/getting-started.md      → "docs/getting-started"   (first-class Markdown page)
  helpers.lua                  → root template scope (funcs + map data defaults)
  pages/page_helpers.tl        → pages template scope (inherited by pages/)
```

The name is the path relative to the scan root, minus the matched extension.
Script files are not templates; a `view/lua` loader feeds their globals into the
directory scopes described under [Directory template scopes](#directory-template-scopes).
`WithDir("views")` moves the scan root one level down and the prefix disappears
with it. The extension is stripped, so `pages/home.gotmpl` and `pages/home.md`
normalize to the same name; the engine does not detect the collision, and raw
templates win over finished Markdown pages when both define a name. Ship one
file per name.

Parsing happens once, at `New`. After construction the engine is read-only: no
registration, no reload, no per-request parse. That is why a template error is a
startup error, and why rendering is cheap.

Layouts and partials are ordinary `html/template` constructs. A page defines its
own name and calls the layout; the layout calls a block the page defined:

```text
{{/* layouts/base.gotmpl */}}
{{ define "layouts/base" }}<main>{{ template "body" . }}</main>{{ end }}

{{/* pages/home.gotmpl */}}
{{ define "body" }}<h1>{{ .Heading }}</h1>{{ end }}
{{ define "pages/home" }}{{ template "layouts/base" . }}{{ end }}
```

Render with `"pages/home"`. Render `"body"` or any other block with `Partial`
when the response should be a fragment rather than a full page.

## Options

`New(fsys fs.FS, opts ...Option)` accepts options in any order. Every option is
a `func(*config)`, applied before parsing.

| Option | Meaning |
|---|---|
| `WithFuncs(funcs template.FuncMap)` | Static funcs available in every template. Calls accumulate — a later call overrides a same-named func and keeps the rest. |
| `WithRequestFuncs(func(*echo.Context) template.FuncMap)` | Resolve template funcs per render from the active Echo context (for example `csrfToken`/`csrfField`). The factory is called with `nil` at construction to establish parse-time signatures, and each `Render` executes a clone with that request's funcs so concurrent requests stay isolated. |
| `WithExtension(ext string)` | Accept files ending in `ext` as raw `html/template` source. Call once per extension. |
| `WithPreprocessor(ext string, fn Preprocessor)` | Accept `ext` and run `fn` on its source before parsing. Registering `.md` here replaces first-class Markdown page handling. |
| `WithDir(dir string)` | Scan this subdirectory of the FS instead of the root. |
| `WithScopes(scopes *ScopeTree)` | Attach per-directory template funcs and data defaults. Nil keeps the single root-scope behavior. |
| `WithMarkdown(md Markdown)` | Configure the shared goldmark pipeline for first-class `.md` pages. Without it the engine uses `DefaultMarkdown()`. |
| `WithMarkdownTemplates()` | Opt first-class `.md` pages into `html/template` parsing after Markdown conversion. Off by default; never enabled by the docs profile. |

The default registered extension is `.gotmpl` only; first-class `.md` pages
load regardless unless `.md` is explicitly registered as an extension or
preprocessor. Registering **any** extension or preprocessor replaces that
`.gotmpl` default, so a project that adds `.jade` must also call
`WithExtension(".gotmpl")` to keep its plain templates. Extensions match by
longest suffix, so `.html.jade` wins over `.jade` when both are registered.

A `Preprocessor` is:

```go
type Preprocessor func(name string, source []byte) (string, error)
```

`name` is the template name (path relative to the scan root, extension
stripped) for error messages. Returning `("", nil)` skips the file. Parse errors
and preprocessor errors both fail `New` with the file path in the message.

## Template bundles

`view.Bundle` is the declarative description of one template set, and
`view.NewBundle(b)` is the single engine-construction seam shared by
`hex/view/provider` and profile renderers such as `hex/site/render` (through
`theme.ViewBundle`). Wiring extensions, preprocessors, funcs, and the injected
`asset` function in one place keeps those consumers from drifting.

| Field | Meaning |
|---|---|
| `Templates fs.FS` | Template filesystem, required; may be an overlay. |
| `Dir string` | Subdirectory to scan; empty scans the root. |
| `Extensions []string` | Raw `html/template` extensions, e.g. `.html`, `.gotmpl`. |
| `Preprocessors map[string]Preprocessor` | Extension → source translator, e.g. `.pug`/`.jade` → `hex/view/jade.New(fsys).Preprocess` for FS-aware includes/extends. |
| `Funcs template.FuncMap` | Template funcs available to every template; root baseline that overrides a same-named root scope entry and may be shadowed by a child scope. |
| `RequestFuncs func(*echo.Context) template.FuncMap` | Request-scoped template funcs resolved from the render's Echo context; `hex/view/provider` uses it for `csrfToken`/`csrfField`. |
| `Asset func(string) string` | Registers the `asset` func when non-nil; `Funcs` wins if both define `asset`. |
| `Scopes *ScopeTree` | Lexical directory scope tree, typically filled by the `view/lua` loader; nil keeps the single root-scope behavior. |
| `Options []Option` | Applied last, so options win over bundle fields. |

`NewBundle` applies fields in a fixed order: `Dir`, `Extensions`,
`Preprocessors` (sorted by extension), `Asset`, `Funcs`, `RequestFuncs`,
`Scopes`, then `Options`. When both `Extensions` and `Preprocessors` are empty
the engine keeps its default `.gotmpl` extension. `view` stays unaware of asset
storage and CSRF: callers pass a resolved URL function and, when needed, a
request-func factory. `hex/view/provider` supplies `csrfToken`/`csrfField` so
gotmpl and Pug layouts and forms render the active session's token (or safe
empty values when no session middleware is configured).

## Directory template scopes

`view.ScopeTree` is the Go foundation for lexical per-directory template
scopes, the seam a script loader uses to supply discovered funcs and data
without changing engine construction. `NewBundle` receives it through
`Bundle.Scopes`; `view.New` receives it through `WithScopes`. A tree whose
only entries are in the root directory keeps one template set, and a nil tree
preserves the original single-scope behavior.

Add a source's exports with `ScopeTree.Add(dir, source, funcs, data)`: `dir` is
slash-separated relative to the template scan root (`""` or `"."` is the root),
`source` labels the origin for error messages, and functions and data share one
lexical name space per directory. The rules are:

- Root entries are inherited by every template.
- Entries in a directory apply to that directory and all descendants.
- A child scope shadows a same-named parent entry.
- Sibling scopes are isolated and cannot see each other's entries.
- A duplicate name in the same directory is a load error naming both sources.

Functions work with either map or struct render data. Data defaults merge only
into a `map[string]any` root — a handler value wins on collision, the caller's
map is not mutated, and a struct root receives functions without bare data
defaults. `Render` and `Partial` select the template scope by template path,
so inherited parent templates and partials work while `Partial` dispatches a
block through its defining template's scope.

Pug `include` and `extends` are compile-time inlining: the included or extended
source becomes part of the caller's template before `html/template` parsing
and therefore uses the caller's scope, not the included component directory's
scope. An included component's local funcs do not leak into the caller; the
component template rendered directly through its own path still uses its own
scope.

The optional `hex/view/lua` loader turns arbitrary `.lua`, `.tl`, and `.fnl`
files into these scope entries: top-level global functions become FuncMap
entries, top-level non-function values become map data defaults, and `local`
definitions stay private. `view/provider` and `site/render` call it before
template parsing; direct callers pass `scripts.Scopes()` to `Bundle.Scopes` or
`WithScopes`. [[Lua template scripts]] covers every rule, including
`SafeHTML`, the `(value, err)` convention, error identity, and embedding.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(fsys fs.FS, opts ...Option) (*Engine, error)` | Walks and parses the FS. A missing FS is an error; a missing scan directory yields an empty engine. |
| `Render` | `func (e *Engine) Render(c *echo.Context, w io.Writer, name string, data any) error` | `echo.Renderer`. Executes the named template against `data`; request-scoped funcs resolve from `c`. |
| `Partial` | `func (e *Engine) Partial(w io.Writer, block string, data any) error` | Executes a `{{ define }}` block. Suited to HTMX and JSON-free fragment responses. |
| `Names` | `func (e *Engine) Names() string` | Comma-joined names of the registered templates, in unspecified order. Used in error messages. |
| `Lookup` | `func (e *Engine) Lookup(name string) *template.Template` | The underlying template, or nil. For tests and lower-level rendering. |
| `Preprocessor` | `type Preprocessor func(name string, source []byte) (string, error)` | The extension seam. |
| `Bundle`, `NewBundle` | `struct`, `func(Bundle) (*Engine, error)` | The single engine-construction seam shared with `view/provider` and `site/render`. |
| `ScopeTree`, `NewScopeTree` | `struct`, `func() *ScopeTree` | Per-directory template scope tree; `Add(dir, source, funcs, data)` records one named source's exports with duplicate detection. |
| `WithScopes` | `func(*ScopeTree) Option` | `view.New` option that attaches a directory scope tree. |
| `WithRequestFuncs` | `func(func(*echo.Context) template.FuncMap) Option` | `view.New` option for request-scoped template funcs. |
| `Loader`, `Page`, `Heading` | `struct` | The Markdown page pipeline and page model. |
| `Loader.Scan`, `Loader.Render`, `Loader.Load`, `Loader.RenderInline` | methods on `*Loader` | Two-phase load (frontmatter only, then bodies) and one-shot/inline helpers. |
| `ParseFrontmatter` | `func([]byte) (map[string]any, []byte, []byte, error)` | The strict frontmatter parser shared with `content` and `site`; returns meta, raw YAML, and body. |
| `DefaultMarkdown`, `Markdown` | `func() Markdown`, `struct` | The shared goldmark configuration and settled defaults. |

`Render` and `Partial` distinguish their misses: `Render` reports
`view: no template "name" (loaded: …)`; `Partial` reports `view: no block
"name"`. Both include a useful list or explanation, so an unknown name is a
handler bug you can see in the response and the log. First-class Markdown pages
are finished HTML content, not `html/template` sources, so `Render` emits them
while `Lookup` returns nil for them unless `WithMarkdownTemplates` was enabled.

`Names` joins the loaded template names in map-iteration order, which is
unspecified and changes between runs. Sort or split it before displaying it, and
treat it as diagnostic output rather than a stable API.

## Using it from a handler

The provider builds the engine and installs it as the renderer on the
`*web.Server`:

```go
func View() *viewprovider.Provider {
	return &viewprovider.Provider{
		FS: views.Files, // //go:embed all:*
	}
}
```

The snippet needs `viewprovider "github.com/jordanbrauer/hex/view/provider"`
and the package that declares `views.Files`. The generated `views.go` uses
`//go:embed all:*` so templates, Markdown pages, and template scripts at any
depth are embedded; see [[Lua template scripts]] for the embed shape.

Register the web provider first: `hex/view/provider` resolves the server from
the container during `Register` and fails if it is absent. The provider:

| Field | Default | Meaning |
|---|---|---|
| `Binding` | `"view"` | Container name for the `*view.Engine`. |
| `WebBinding` | `"http"` | Container name of the `*web.Server` to attach to. |
| `FS` | required | Template filesystem, usually `//go:embed`. |
| `Dir` | `""` | Subdirectory to scan; empty means the FS root. |
| `Options` | `nil` | Extra `view.Option` values, e.g. `WithFuncs`. |

### Asset URLs in templates

When `hex/web/provider` has mounted a built frontend, it binds the set as
`"assets"`. This provider optionally resolves that binding during its own
`Register` and injects the standard `asset` func:

```text
{{ asset "css/app.css" }}  →  /assets/css/app.css
```

The name resolves through `asset.Assets.URL`, so a Vite manifest or a configured
`URLBase` applies without any app code (see [[Assets]]). `hex/view` itself stays
unaware of asset storage: the func is a plain `template.FuncMap` entry the
provider adds.

The dependency is optional in both directions. Without an `"assets"` binding the
engine is built with no `asset` func — a template that calls it fails at parse
time, which is a startup error, not a silent wrong URL. `WithFuncs` calls merge,
so an app's own funcs and the injected `asset` coexist; an app func with the same
name wins.

The provider also always injects request-scoped `csrfToken` and `csrfField`
funcs for gotmpl and Pug templates. They return the active session's CSRF token
and hidden `_csrf` field markup through `hex/web/csrf`, and degrade to empty
values when the app has no session middleware. See [[CSRF]] for the token
contract and generated frontend snippets.

Then a handler renders a page:

```go
package handler

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"github.com/jordanbrauer/hex/view"
)

// Controller renders pages through the engine the provider installed.
type Controller struct {
	engine *view.Engine
}

func (h *Controller) Home(c *echo.Context) error {
	return c.Render(http.StatusOK, "pages/home", map[string]any{
		"Title": "Home",
	})
}
```

If the app needs the engine outside a handler — a mailer, a PDF job, a test —
resolve `*view.Engine` from the [[Container]] under `"view"`.

The option snippets below are excerpts: `views.FS` is the app's embedded
template filesystem (and `viewmd`/`viewjade` are the compatibility adapter and
Jade imports in the package docs).

## Markdown pages and frontmatter

`.md` is a first-class page type alongside `.gotmpl`, `.html`, `.jade`, and
`.pug`. `view.New` loads it by default unless `.md` is explicitly registered as
an extension or `Preprocessor`. Frontmatter is parsed strictly and stripped before the body
goes through the shared `Markdown` builder; frontmatter keys are not passed as
template data (render data comes from the argument to `Render`).

### Frontmatter rules

Frontmatter is optional. When present it is a YAML mapping delimited by a `---`
opening fence at the first non-blank line and a closing `---` fence on its own
line. The parser is strict about syntax and shape, consistently for app pages,
the [[Content]] facade, and the site docs profile:

- An unterminated fence, invalid YAML, or a non-mapping frontmatter root fails
  load/scan with an error naming the source path.
- A file with no frontmatter yields empty metadata and nil raw bytes, not an
  error.
- Unknown keys stay tolerated at the parser layer: `view` exposes untyped `Meta`
  plus raw `Frontmatter` bytes; callers decode typed structs with
  `content.Unmarshal` or the site profile decodes its known fields and keeps
  the rest in `Extra`.

### Markdown defaults and migration

`Markdown` configures the one goldmark builder shared by view pages, the
content facade, and the docs profile. `DefaultMarkdown()` returns the settled
defaults; passing `WithMarkdown(md)` overrides them for first-class `.md`
pages. The zero `Markdown` value is minimal, safe CommonMark only.

| Option | Default | Notes |
|---|---|---|
| `GFM` | on | tables, strikethrough, task lists, autolinks |
| `Footnotes` | on | |
| `DefinitionList` | off | opt-in |
| `Typographer` | on | smart quotes, dashes, ellipses |
| `Linkify` | on | bare URLs |
| `Highlight` | on | class-based chroma only: no inline styles, no line numbers, empty class prefix, default `github` style; the theme stylesheet owns colors |
| `Unsafe` | off | raw HTML is not rendered unless opted in |
| `WithAttribute` | off | heading attribute syntax is opt-in |
| `Extensions` | none | caller-supplied extenders applied after built-ins |
| Auto heading IDs | always on | TOC IDs always match rendered anchors |

Migration from the old `view/md` defaults:

- `goldmark-meta` tolerant stripping is gone. Malformed, unterminated, or
  non-mapping frontmatter that previously rendered now fails at load/`New` time.
  An opening `---` followed by a closing `---` is frontmatter and must contain a
  valid YAML mapping.
- `Unsafe` changed from on to off. App `.md` pages embedding raw HTML must opt
  in through `WithMarkdown` (`md := view.DefaultMarkdown(); md.Unsafe = true`);
  docs projects can set `[markdown] unsafe = true`.
- `WithAttribute` changed from on to off. Pages using `{#id}` heading
  attributes must opt in.
- `DefinitionList` changed from on to off. Pages using definition lists must
  opt in; content and site output is unchanged.
- Class-based highlighting is one output contract with an empty class prefix
  and no line numbers, matching the checked-in `chroma.css` selectors.
  Highlighting can still be disabled per pipeline config.

```go
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),
	view.WithMarkdown(view.DefaultMarkdown()),
)
```

### Template expressions in Markdown

`.md` is content by default, not an `html/template` action source. The body is
converted to HTML, and `TOC` and `PlainText` derive from the same AST; the HTML
is not re-parsed for `{{ ... }}`. Literal `{{` in code fences, inline code,
examples, and prose remains literal. The docs profile always uses this default.

An app `.md` page can evaluate template expressions only through the explicit
engine-wide opt-in:

```go
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),
	view.WithMarkdownTemplates(),
)
```

With `WithMarkdownTemplates()` the post-Markdown HTML is parsed as an
`html/template` source, so `{{ ... }}` is an action evaluated at render time;
escape literal braces with normal `html/template` syntax. The rule is never
path-specific, and the docs profile never opts in.

### Legacy `view/md` adapter

`hex/view/md` remains for existing `Preprocessor` callers. `viewmd.Preprocess`
uses the shared strict frontmatter parser and safe Markdown defaults;
`viewmd.New` keeps a caller-supplied goldmark builder but still strips
frontmatter through the shared parser. Both convert Markdown to HTML and feed
it through `html/template` as before, so existing action-evaluating callers keep
working. `viewmd.Default()` returns `view.DefaultMarkdown().Build()`. All three
are deprecated; new code uses first-class `.md` pages, `WithMarkdown`, and the
explicit template opt-in.

```go
// Legacy compatibility adapter: strict frontmatter, safe defaults, actions
// still evaluated because the preprocessor output goes through html/template.
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),
	view.WithPreprocessor(".md", viewmd.Preprocess),
)
```

Raw HTML is no longer trusted by default in either path. On a first-class page,
opt in through `WithMarkdown` (`md := view.DefaultMarkdown(); md.Unsafe = true`);
for the legacy adapter, pass `viewmd.New` a custom goldmark builder configured
with `html.WithUnsafe()`. Never enable it for user-supplied Markdown.

## The page loader

`view.Loader` loads a tree of Markdown files from an `fs.FS` into `Page`
values. It is the one page loader behind [[Content]] and the [[Site engine]]'s
docs profile.

| `Page` field | Meaning |
|---|---|
| `Path` | Path inside the source FS, e.g. `guides/install.md`. |
| `Slug` | URL-ish identifier; default is path minus extension, lowercased, spaces to hyphens, rooted with `/`. |
| `Meta` | Parsed frontmatter, untyped (`map[string]any`). |
| `Frontmatter` | Raw YAML between the fences; nil when absent. |
| `HTML` | Rendered body (`template.HTML`); empty after `Scan`. |
| `PlainText` | Body with markup stripped, for search and MCP-style tools. |
| `TOC` | `[]Heading{Level, ID, Text}` in document order; IDs match rendered anchors. |
| `Modified` | FS modification time when supplied; `embed.FS` does not supply one. |

The build is two-phase so cross-file render context (for example a wikilink
resolver seeded from every page's title) exists before any body renders:

```text
Scan   walk included *.md files, strict frontmatter, slug, sort, reject duplicate slugs
       └─ Page{Path, Slug, Meta, Frontmatter, Modified} (no HTML/TOC/PlainText yet)
seed   caller builds cross-file context (e.g. site.Resolver)
Render per page: BodyTransform → shared goldmark render (one AST → HTML/TOC/PlainText)
       → HTMLTransform/TOCTransform/PlainTextTransform → Finalize → Rendered
Load   Scan + Render convenience when no cross-file context is needed
```

| `Loader` field | Role |
|---|---|
| `Source fs.FS` | Required source tree. |
| `Include func(path string) bool` | Path predicate; nil loads every `.md`. |
| `Slug func(path string) string` | Slug override; duplicate slugs fail `Scan` naming both paths. |
| `Mark Markdown` | Shared goldmark config; zero value is minimal safe CommonMark. |
| `BodyTransform` | Rewrites post-frontmatter markdown before parsing (the `markdown.source` hook plugs in here). |
| `HTMLTransform`, `TOCTransform`, `PlainTextTransform` | Filter each rendered artifact independently. |
| `Finalize` | Replaces a page after the artifact transforms. |
| `Rendered` | Observes each finalized page. |

`RenderInline` renders one snippet (for example an infobox value) through the
same pipeline after `Scan`. The loader stores the current page's source path in
the goldmark parser context; extensions read it with `PagePath(pc)` and
`ContextPath` is the key.

## Map roots versus structs

`Render`, `Partial`, and page rendering accept `any`. Typed structs stay
supported; there is no reflection-based struct-to-map conversion and no method
rewriting.

Template functions live in `template.FuncMap` and work with any root shape.
Template-scope values merge only into a `map[string]any` root; a struct-root
page gets script functions but not bare script values. The docs profile renders
every theme page with an explicitly constructed map root whose keys mirror the
existing view-model field names — `Title`, `Site`, `Tokens`, `NavSections`,
plus page-specific keys such as `Entry`, `Verification`, `Section`, `Entries`,
`Tag`, `Tags`, `Stats`, `Freshness`, `Lexicon`, `Query`, `Hits`, `Status`, and
`Sections`. Nested values stay the typed domain values, so `.Entry.Title`,
`.Site.Title`, and the rest keep working while directory-scope script values
merge into the same root map. See [[Site rendering and themes]] and
[[Lua template scripts]].

## Pug/Jade templates

`hex/view/jade` wraps the maintained fork
[jordanbrauer/jade](https://github.com/jordanbrauer/jade) v0.2.0 as a
`Preprocessor`. Pug source (`.pug` canonical, `.jade` compatibility alias) is
indentation-based; the compiler transpiles it to `html/template` source, so the
rest of the engine is unchanged.

Build an FS-aware compiler so `include` and `extends` directives resolve
through the same `fs.FS` (embed, directory, or merged theme overlay) as the
page templates:

```go
compiler := viewjade.New(views.FS)
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),                       // keep plain templates
	view.WithPreprocessor(".pug", compiler.Preprocess),
	view.WithPreprocessor(".jade", compiler.Preprocess), // compatibility alias
)
```

Package-level `viewjade.Preprocess` remains compatible with the preprocessor
shape and resolves includes against the OS filesystem, matching upstream
`jade.Parse`. Use `viewjade.WithDir` to scope an FS-aware compiler to the same
subdirectory as `view.WithDir`.

Both `.pug` and `.jade` are accepted when both are registered. Because the
extension is stripped, `pages/home.pug` and `pages/home.gotmpl` share the name
`pages/home`; ship one of them, not both. `hex init --web --frontend js|ts
--templating jade` and `hex make frontend --templating jade` scaffold the Pug
starter views and wire this FS-aware compiler into `app/provider/view.go`;
`gohtml` remains the default. Pug uses one Go-expression subset:
bare identifiers resolve to the render root and function calls use parentheses
(`p= Message` becomes `<p>{{ .Message }}</p>`, and `p= greet(Name)` calls a
template func), which is what lets a Pug page extend a layout, read render
data, or call directory-scope script funcs. `jade.RuntimeFuncMap()` supplies
compiler runtime helpers (such as `safeHTML`, arithmetic helpers, `list`, and
`spreadAttrs`), and `jade.MergeFuncs(layers...)` merges them with app and theme
funcs; see [[Lua template scripts]] for the script side of that seam.

HTMX, Alpine, and Tailwind attribute names and quoted values pass through the
compiler verbatim; only explicit `#{...}`/`!{...}` interpolation or expression
attributes become template actions.

## Example

This program builds an engine over an in-memory FS — the same construction path
as an embedded `web/views/`, without a repository of fixtures — renders a page
through a layout, renders a partial, renders a first-class Markdown page with
literal braces, and runs the Jade preprocessor:

```go
package main

import (
	"fmt"
	"os"
	"sort"
	"strings"
	"testing/fstest"

	"github.com/jordanbrauer/hex/view"
	viewjade "github.com/jordanbrauer/hex/view/jade"
)

func main() {
	views := fstest.MapFS{
		"layouts/base.gotmpl": {
			Data: []byte(`{{ define "layouts/base" }}<main>{{ template "body" . }}</main>{{ end }}`),
		},
		"pages/home.gotmpl": {
			Data: []byte(`{{ define "body" }}<h1>{{ .Heading }}</h1>` +
				`{{ template "partials/greeting" . }}{{ end }}` +
				`{{ define "pages/home" }}{{ template "layouts/base" . }}{{ end }}`),
		},
		"partials/greeting.gotmpl": {
			Data: []byte(`{{ define "partials/greeting" }}<p>Hello, {{ .Name }}!</p>{{ end }}`),
		},
		"pages/guide.md": {
			Data: []byte("---\ntitle: Guide\n---\n\n## Hello\n\nSome **bold** text and literal {{ braces }}.\n"),
		},
	}

	compiler := viewjade.New(views)
	engine, err := view.New(views,
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".jade", compiler.Preprocess),
	)
	if err != nil {
		panic(err)
	}

	names := strings.Split(engine.Names(), ", ")
	sort.Strings(names)
	fmt.Println("templates:", strings.Join(names, ", "))

	data := map[string]any{"Heading": "Welcome", "Name": "world"}
	if err := engine.Render(nil, os.Stdout, "pages/home", data); err != nil {
		panic(err)
	}

	fmt.Println()

	if err := engine.Partial(os.Stdout, "partials/greeting", map[string]any{"Name": "htmx"}); err != nil {
		panic(err)
	}

	fmt.Println()

	if err := engine.Render(nil, os.Stdout, "pages/guide", nil); err != nil {
		panic(err)
	}

	fmt.Println()

	html, err := viewjade.Preprocess("pages/home.jade", []byte("p= Message\n"))
	if err != nil {
		panic(err)
	}

	fmt.Printf("jade: %s", html)

	if engine.Lookup("pages/nope") == nil {
		fmt.Println("missing: pages/nope not loaded")
	}
}
```

```text
templates: body, layouts/base, pages/guide, pages/home, partials/greeting
<main><h1>Welcome</h1><p>Hello, world!</p></main>
<p>Hello, htmx!</p>
<h2 id="hello">Hello</h2>
<p>Some <strong>bold</strong> text and literal {{ braces }}.</p>

jade: <p>{{ .Message }}</p>missing: pages/nope not loaded
```

`Names()` lists every loaded template and Markdown page; the example sorts it
because the engine's own order is unspecified. The Markdown page keeps
`{{ braces }}` literal because it is content by default. The last line is the
`Lookup` miss a handler would see as a `Render` error.

## Failure modes

| Situation | Result |
|---|---|
| `view.New(nil, …)` | `view: fs.FS is nil`. |
| Scan directory does not exist | Empty engine, no error. Rendering anything then reports a miss. |
| Template source does not parse | `New` fails with `view: parse <path>: …`; nothing is served. |
| Preprocessor returns an error | `New` fails with `view: preprocess <path>: …`. |
| Preprocessor returns `("", nil)` | The file is skipped. |
| Unterminated frontmatter fence in a `.md` page | `New`/`Scan` fails with `view: <path>: unterminated frontmatter fence`. |
| Invalid YAML or non-mapping frontmatter root | `New`/`Scan` fails with `view: <path>: frontmatter: …`. |
| `WithMarkdownTemplates` page HTML does not parse as `html/template` | `New` fails with `view: parse <path>: …`. |
| Duplicate slug in `Loader.Scan` | `view: duplicate slug "/x" (a.md and b.md)`. |
| `Render`/`Partial` names an unknown template or block | Error naming the miss; `Render` lists the loaded templates. |
| `Render` is called on a zero `Engine` | `view: engine not initialised`. |
| Two raw templates normalize to the same name | The later file parsed replaces the earlier one under that name; a Markdown page and raw template of one name resolve to the raw template on `Render`. |
| Template func missing at render | `html/template` execution error naming the function. |
| Data does not match the template's expectations | Execution error from `html/template`; escaping is never skipped. |
| `.jade` registered without `.gotmpl` | Plain `.gotmpl` files are not loaded — register the extension explicitly. First-class `.md` pages still load unless `.md` is registered as an extension or preprocessor. |
| Template script fails to load | `view/lua` error naming the script path (and both scripts for a same-scope duplicate global). |

## Threading and ownership

- An `Engine` is built once and read-only afterwards. Because each render writes
  to its own writer and executes against its own data, one engine can serve every
  handler in a concurrent server.
- Each render gets its own writer and data; the engine keeps no per-request
  state. `html/template` escaping is per-execution.
- Template funcs must be registered at construction. A func that closes over
  mutable state is your synchronization problem, not the engine's.
- The engine does not own the FS. The application embeds or supplies it and is
  responsible for its contents.
- The provider binds the engine as a singleton and closes the `view/lua` loader
  in `Shutdown`; see [[Providers]] for the Register/Boot split and
  [[Lua template scripts]] for pooled Lua state ownership.

## References

- GoDoc: [`hex/view`](https://pkg.go.dev/github.com/jordanbrauer/hex/view),
  [`hex/view/md`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/md),
  [`hex/view/jade`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/jade),
  [`hex/view/lua`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/lua),
  [`hex/view/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/provider)
- ADR-0028 (`docs/adr/0028-unified-view-docs-pipeline.md`) — view owns the
  single Page model, strict frontmatter parser, shared goldmark builder, and
  template bundle seam.
- Upstream: [html/template](https://pkg.go.dev/html/template),
  [goldmark](https://github.com/yuin/goldmark),
  [jordanbrauer/jade](https://github.com/jordanbrauer/jade)
- decision-9 — theme rendering goes through this engine rather than a bespoke
  renderer; the site's renderer is built through `view.NewBundle`.
- Tests: `view/view_test.go`, `view/loader_test.go`, `view/markdown_test.go`,
  `view/bundle_test.go`, `view/scope_test.go`, `view/lua/lua_test.go`,
  `view/md/md_test.go`, `view/md/adapter_test.go`, `view/jade/jade_test.go`
- Example: `examples/swapi/app/provider/view.go` embeds views and installs the
  provider; `examples/swapi/app/controller/controllers.go` renders pages;
  `examples/wiki/` demonstrates theme template scripts; `examples/pug/` shows a
  minimal Pug layout/page + feature mixin with an HTMX time component template
  and Alpine state; `examples/jade-lua/` adds a root Lua data file to the same
  hello-world shape.
- Related: [[Lua template scripts]], [[Template scripts]], [[Content]],
  [[HTTP server]], [[Providers]], [[Container]], [[Site rendering and themes]]
