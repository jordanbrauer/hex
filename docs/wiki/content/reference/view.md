---
title: Views
summary: "The html/template engine: file naming, layouts and partials, funcs, the Markdown and Jade preprocessors, the Render/Partial API, and the view provider."
aliases: [view, hex/view, view engine, templates, html/template, gotmpl, layouts, partials, markdown templates, jade, pug, htmx fragments, hex/view/md, hex/view/jade]
tags: [reference, templates]
verified_until: 2027-06-08
infobox:
  package: "`hex/view`"
  provider: "`hex/view/provider`"
  subpackages: "`hex/view/md`, `hex/view/jade`"
  related: "[[HTTP server]], [[Site hooks]], [[Container]]"
---

# Views

`hex/view` renders server-side HTML from Go's `html/template`. It loads every
matching template file from an `fs.FS` once at construction and exposes the
result with a small API: `Render` for full pages, `Partial` for fragments, and
`Lookup` for direct access. It implements `echo.Renderer`, so handlers call
`c.Render(status, name, data)` on a server built by [[HTTP server|hex/web]].

Two preprocessor subpackages plug into the same engine: `hex/view/md` converts
Markdown to HTML with goldmark, and `hex/view/jade` transpiles Jade/Pug to
`html/template` source. Both run at construction time, so a `.md` or `.jade`
file can still contain `{{ .Value }}` expressions.

hex adds no template syntax, no layout resolution rules, and no helper
functions. Layouts and partials compose with standard `{{ define }}` and
`{{ template }}`; funcs arrive through `WithFuncs`. The vocabulary is exact: a
**template** is one file in the set, a **block** is a `{{ define }}` name, a
**partial** is a block rendered on its own, and the **engine** is the parsed
`*template.Template` plus its options.

## When to use it

- A server-rendered app embeds its `web/views/` directory and hands the
  `embed.FS` to `hex/view/provider`, which installs the engine as the server's
  renderer.
- A handler responds with `c.Render(http.StatusOK, "pages/home", data)`.
- An HTMX endpoint responds with `engine.Partial(w, "partials/row", data)` — or
  a handler renders a block directly, without a page layout.
- A theme or documentation site parses app-supplied templates; `hex/site`
  builds its renderer on this engine (see [[Site rendering and themes]] for the
  theme contract and page views).
- A custom file syntax (a DSL, an alternate markdown pipeline) registers a
  `Preprocessor`.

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
  docs/getting-started.md      → "docs/getting-started"   (after Markdown)
```

The name is the path relative to the scan root, minus the matched extension.
`WithDir("views")` moves the scan root one level down and the prefix disappears
with it. The extension is stripped, so `pages/home.gotmpl` and `pages/home.md`
normalize to the same name; the engine does not detect the collision, and the
file parsed last (lexical walk order) replaces the earlier one. Ship one file per
name.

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
| `WithFuncs(funcs template.FuncMap)` | Funcs available in every template. Set at construction; there is no per-render func map. Calls accumulate — a later call overrides a same-named func and keeps the rest. |
| `WithExtension(ext string)` | Accept files ending in `ext` as raw `html/template` source. Call once per extension. |
| `WithPreprocessor(ext string, fn Preprocessor)` | Accept `ext` and run `fn` on its source before parsing. |
| `WithDir(dir string)` | Scan this subdirectory of the FS instead of the root. |

The default is `.gotmpl` only. Registering **any** extension or preprocessor
replaces that default, so a project that adds `.jade` must also call
`WithExtension(".gotmpl")` to keep its plain templates. Extensions match by
longest suffix, so `.html.jade` wins over `.jade` when both are registered.

A `Preprocessor` is:

```go
type Preprocessor func(name string, source []byte) (string, error)
```

`name` is the template name (path relative to the scan root, extension
stripped) for error messages. Returning `("", nil)` skips the file. Parse errors
and preprocessor errors both fail `New` with the file path in the message.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(fsys fs.FS, opts ...Option) (*Engine, error)` | Walks and parses the FS. A missing FS is an error; a missing scan directory yields an empty engine. |
| `Render` | `func (e *Engine) Render(_ *echo.Context, w io.Writer, name string, data any) error` | `echo.Renderer`. Executes the named template against `data`. |
| `Partial` | `func (e *Engine) Partial(w io.Writer, block string, data any) error` | Executes a `{{ define }}` block. Suited to HTMX and JSON-free fragment responses. |
| `Names` | `func (e *Engine) Names() string` | Comma-joined names of the registered templates, in unspecified order. Used in error messages. |
| `Lookup` | `func (e *Engine) Lookup(name string) *template.Template` | The underlying template, or nil. For tests and lower-level rendering. |
| `Preprocessor` | `type Preprocessor func(name string, source []byte) (string, error)` | The extension seam. |

`Render` and `Partial` distinguish their misses: `Render` reports
`view: no template "name" (loaded: …)`; `Partial` reports `view: no block
"name"`. Both include a useful list or explanation, so an unknown name is a
handler bug you can see in the response and the log.

`Names` joins the loaded template names in map-iteration order, which is
unspecified and changes between runs. Sort or split it before displaying it, and
treat it as diagnostic output rather than a stable API.

## Using it from a handler

The provider builds the engine and installs it as the renderer on the
`*web.Server`:

```go
func View() *viewprovider.Provider {
	return &viewprovider.Provider{
		FS: views.Files, // //go:embed layouts pages
	}
}
```

The snippet needs `viewprovider "github.com/jordanbrauer/hex/view/provider"`
and the package that declares `views.Files`.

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
template filesystem and `viewmd`/`viewjade` are the import aliases shown in the
package docs.

## Markdown templates

`hex/view/md` turns `.md` files into HTML at construction. The defaults are
goldmark with GFM (tables, task lists, strikethrough, autolinks), footnotes,
definition lists, typographer smart quotes and dashes, linkification of bare
URLs, `goldmark-meta` for frontmatter, auto heading IDs, and chroma syntax
highlighting with CSS classes.

```go
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),
	view.WithPreprocessor(".md", viewmd.Preprocess),
)
```

`viewmd.Preprocess` uses the shared default goldmark instance. `viewmd.Default()`
returns a new goldmark value configured with the same extensions, for a pipeline
of your own; `viewmd.New(md goldmark.Markdown)` binds an entirely custom
instance:

```go
custom := goldmark.New(
	goldmark.WithExtensions(extension.GFM), // plus your own extensions
)

engine, err := view.New(views.FS, view.WithPreprocessor(".md", viewmd.New(custom)))
```

Two behaviours to know:

- **Frontmatter is stripped, not exposed.** A leading `---` YAML block is
  tolerated and removed from the output; the parsed keys are not passed to the
  template. Dynamic data still comes from the map you hand `Render`.
- **Raw HTML is trusted.** `html.WithUnsafe()` lets HTML pass through, on the
  same trust model as a `.gotmpl` file: templates are developer-authored, not
  user input. Do not render user-supplied Markdown with this configuration.

Heading IDs come from goldmark's auto-ID parser, so `## The Heading Text`
becomes `<h2 id="the-heading-text">`. Chroma emits classes only; the stylesheet
is yours.

## Jade templates

`hex/view/jade` wraps [Joker/jade](https://github.com/Joker/jade) as a
`Preprocessor`. Jade source is indentation-based; `jade.Parse` transpiles it to
`html/template` source, so the rest of the engine is unchanged.

```go
engine, err := view.New(views.FS,
	view.WithExtension(".gotmpl"),             // keep plain templates
	view.WithPreprocessor(".jade", viewjade.Preprocess),
	view.WithPreprocessor(".pug", viewjade.Preprocess),
)
```

Both `.jade` and `.pug` are accepted when both are registered. Because the
extension is stripped, `pages/home.jade` and `pages/home.gotmpl` share the name
`pages/home`; ship one of them, not both. Expressions survive transpilation
(`p= .Message` becomes `<p>{{ .Message }}</p>`), which is what lets a Jade page
call a layout or read the render data.

## Example

This program builds an engine over an in-memory FS — the same construction path
as an embedded `web/views/`, without a repository of fixtures — renders a page
through a layout, renders a partial, and runs both preprocessors:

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
	viewmd "github.com/jordanbrauer/hex/view/md"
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
	}

	engine, err := view.New(views,
		view.WithExtension(".gotmpl"),
		view.WithPreprocessor(".md", viewmd.Preprocess),
		view.WithPreprocessor(".jade", viewjade.Preprocess),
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

	html, err := viewmd.Preprocess("post.md", []byte("## Hello\n\nSome **bold** text.\n"))
	if err != nil {
		panic(err)
	}

	fmt.Printf("md: %s", html)

	html, err = viewjade.Preprocess("pages/home.jade", []byte("p= .Message\n"))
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
templates: body, layouts/base, pages/home, partials/greeting
<main><h1>Welcome</h1><p>Hello, world!</p></main>
<p>Hello, htmx!</p>
md: <h2 id="hello">Hello</h2>
<p>Some <strong>bold</strong> text.</p>
jade: <p>{{ .Message }}</p>missing: pages/nope not loaded
```

`Names()` lists every loaded template; the example sorts it because the engine's
own order is unspecified. The last line is the `Lookup` miss a handler would see
as a `Render` error.

## Failure modes

| Situation | Result |
|---|---|
| `view.New(nil, …)` | `view: fs.FS is nil`. |
| Scan directory does not exist | Empty engine, no error. Rendering anything then reports a miss. |
| Template source does not parse | `New` fails with `view: parse <path>: …`; nothing is served. |
| Preprocessor returns an error | `New` fails with `view: preprocess <path>: …`. |
| Preprocessor returns `("", nil)` | The file is skipped. |
| `Render`/`Partial` names an unknown template or block | Error naming the miss; `Render` lists the loaded templates. |
| `Render` is called on a zero `Engine` | `view: engine not initialised`. |
| Two files normalize to the same name | The later file parsed replaces the earlier one under that name. |
| Template func missing at render | `html/template` execution error naming the function. |
| Data does not match the template's expectations | Execution error from `html/template`; escaping is never skipped. |
| `.jade`/`.md` registered without `.gotmpl` | Plain `.gotmpl` files are not loaded — register the extension explicitly. |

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
- The provider binds the engine as a singleton; see [[Providers]] for the
  Register/Boot split.

## References

- GoDoc: [`hex/view`](https://pkg.go.dev/github.com/jordanbrauer/hex/view),
  [`hex/view/md`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/md),
  [`hex/view/jade`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/jade),
  [`hex/view/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/view/provider)
- Upstream: [html/template](https://pkg.go.dev/html/template),
  [goldmark](https://github.com/yuin/goldmark),
  [Joker/jade](https://github.com/Joker/jade)
- decision-9 — theme rendering goes through this engine rather than a bespoke
  renderer; the site's renderer is built on `view.New`.
- Tests: `view/view_test.go`, `view/md/md_test.go`, `view/jade/jade_test.go`
- Example: `examples/swapi/app/provider/view.go` embeds views and installs the
  provider; `examples/swapi/app/controller/controllers.go` renders pages.
- Related: [[HTTP server]], [[Providers]], [[Container]], [[Site hooks]]
