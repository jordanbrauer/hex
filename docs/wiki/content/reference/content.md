---
title: Content
summary: "The opinion-free compatibility facade over hex/view's page loader: the shared Page model, strict YAML frontmatter, the shared goldmark pipeline, two-phase Scan/Render loading, slugs, include filtering, and the provider."
aliases: [hex/content, content loader, markdown loader, frontmatter loader, content pipeline, content provider, content facade]
tags: [reference, content]
verified_until: 2027-06-08
infobox:
  package: "`hex/content`"
  provider: "`hex/content/provider`"
  config: "`content.*` ([[Configuration]])"
  related: "[[Views]], [[Site engine]], [[Providers]], [[Configuration]]"
---

# Content

`hex/content` is the opinion-free compatibility facade over the [[Views|hex/view]]
page pipeline (ADR-0028, `docs/adr/0028-unified-view-docs-pipeline.md`). `Page`,
`Heading`, `Markdown`, and `Loader` are aliases of the `hex/view` types, so
existing `content.Loader`, `content.Page`, `content.Markdown`, and
`content.Unmarshal` callers keep working while the page model, strict
frontmatter parser, goldmark builder, and two-phase loader live in one place.
ADR-0019 is superseded.

The package stays deliberately **opinion-free**: it attaches no meaning to a
tag, alias, owner, or section. It produces untyped metadata plus rendered HTML,
plaintext, and an outline; typed interpretation is the caller's job (see
`content.Unmarshal`), and docs opinions such as wikilinks and callouts arrive as
caller-supplied goldmark extensions. [[Site engine|hex/site]] is the main
consumer and builds its docs profile directly on view pages, with no separate
Markdown or frontmatter implementation.

## When to use it

- In existing code that imports `hex/content` for markdown loading: the API is
  unchanged, and it now delegates to `hex/view`.
- For new code, use [[Views]]'s `view.Loader`, `view.Page`,
  `view.DefaultMarkdown`, and `view.Markdown` directly; `content` is a
  compatibility facade, not a second pipeline.
- To load markdown from an `embed.FS`, `os.DirFS`, or any other `fs.FS` into
  HTML, plaintext, and a table of contents through the shared pipeline.
- To decode a page's raw frontmatter into your own typed struct with
  `content.Unmarshal`.
- To render a frontmatter value (an infobox row, a caption) through the same
  pipeline with `Loader.RenderInline`.
- In a hex app through `hex/content/provider`, which binds a configured
  `*content.Loader` under `"content"`.

Do not use it as a site generator, a CMS, or a wiki. Sections, tags, backlinks,
search, and routes are [[Site engine]] concerns. Do not use it to render
non-markdown templates either; that is [[Views]].

## The mental model

`Page`, `Heading`, `Markdown`, and `Loader` are aliases of `view`'s types; the
diagram is the one shared loader [[Views]] documents:

```text
fs.FS
  │
  ├─ Scan     walk *.md, strict frontmatter, slug, sort, reject duplicate slugs
  │            └─ Page{Path, Slug, Meta, Frontmatter, Modified}
  │                 (no HTML / PlainText / TOC yet)
  │
  ├─ caller seeds cross-file context
  │            (e.g. site.Resolver built from every page's title)
  │
  └─ Render   one parse per page: HTML, PlainText, TOC
               └─ Page{…, HTML, PlainText, TOC}
```

`Load` is `Scan` followed by `Render`, for content that needs no cross-file
render context. The split exists so a renderer can resolve links against the
whole corpus before any body is parsed — that is the order [[Site engine|hex/site]] uses.

## The page model

`content.Page` is an alias of `view.Page`:

| `Page` field | Meaning |
|---|---|
| `Path` | The file's path inside the source FS, e.g. `guides/install.md`. |
| `Slug` | URL-ish identifier; default derivation is described below. |
| `Meta` | Parsed frontmatter, untyped (`map[string]any`). |
| `Frontmatter` | Raw YAML between the fences, for typed or order-preserving decodes. Nil when absent. |
| `HTML` | Rendered body (`template.HTML`); empty after `Scan`. |
| `PlainText` | Body with markup stripped; for search and MCP-style tools. |
| `TOC` | `content.Heading{Level, ID, Text}` in document order; IDs match `HTML` anchors. |
| `Modified` | File modification time when the FS supplies one; `embed.FS` does not. |

### Frontmatter

The strict parser is shared with `view` and the site docs profile. A page may
open with a `---` fence, YAML, then a closing `---` fence. The fence must start
at the first non-blank line and the opening fence must end its own line; `---x`
is body text. A file with no frontmatter scans with an empty `Meta` map and a
nil `Frontmatter`.

The parser is strict about syntax and shape: an unterminated fence, invalid
YAML, or a non-mapping frontmatter root is an error naming the source path. The
old tolerant `goldmark-meta` stripping is gone for app pages too, so malformed
frontmatter that previously rendered now fails at scan/build time.

`Meta` is untyped on purpose. Decode it into your own schema with
`content.Unmarshal`:

```go
var fm struct {
	Title string   `yaml:"title"`
	Tags  []string `yaml:"tags"`
}

if err := content.Unmarshal(page, &fm); err != nil {
	return err
}
```

`Unmarshal` decodes the raw YAML, so `yaml.Node` targets work for
order-preserving access, and a page without frontmatter leaves the target at its
zero value. It never sees the body. Unknown keys stay in `Meta` and in the raw
bytes.

### Markdown pipeline

`content.Markdown` is an alias of `view.Markdown`, and `view.DefaultMarkdown()`
returns the settled defaults shared by app pages, this facade, and the site
docs profile:

| Field | Effect | Shared default |
|---|---|---|
| `GFM` | Tables, strikethrough, task lists, autolinks. | on |
| `Footnotes` | `[^1]`-style footnotes. | on |
| `DefinitionList` | Definition lists. | off |
| `Typographer` | Smart quotes, dashes, ellipses. | on |
| `Linkify` | Bare URLs become links. | on |
| `Highlight` | Chroma highlighting, class-based output. | on |
| `Unsafe` | Pass raw HTML through instead of escaping it. | off |
| `WithAttribute` | Heading attribute syntax (`{#id}`). | off |
| `Extensions` | Caller-supplied `goldmark.Extender`s, applied after the built-ins. | none |

The **zero value** is a minimal, safe pipeline: CommonMark only, raw HTML
escaped, no extensions. The docs-friendly defaults above live in
`view.DefaultMarkdown` and in the provider's embedded config, so setting
fields by hand means setting all of them.

`Highlight` produces class-based markup with an empty class prefix and no line
numbers, so one stylesheet contract covers app pages, content, and docs. The
site's stylesheet owns the colors. `Unsafe` is the one flag to think about:
turning it on trusts authored HTML verbatim.

Migration notes for callers coming from the old `content` pipeline: the
defaults and output are unchanged for content and docs pages, while `.md`
app pages now use the same safe defaults (`Unsafe` off, `WithAttribute` off,
`DefinitionList` off) as described in [[Views]]. `content` no longer ships a
separate goldmark builder; a custom extension still plugs in through
`Markdown.Extensions`.

### Slugs

The default slug is the path minus its extension, lowercased, spaces to
hyphens, rooted with `/`:

```text
guides/Getting Started.md  →  /guides/getting-started
```

Override derivation with `Loader.Slug func(path string) string`. Whatever the
deriver returns must be unique: two pages with the same slug fail the scan with
an error naming both paths.

`Include func(path string) bool` filters which paths load. It receives the
slash-separated path inside the source FS, after the `.md` check, and `nil`
includes every markdown file. It is a plain path predicate — content has no
section concept. [[Site engine|hex/site]] does not expose it: a site build
scans everything and filters with the `entry.include` hook instead.

> [!WARNING]
> `draft: true` is not an include rule. Content attaches no meaning to
> frontmatter keys, so a draft page loads and renders like any other. The site
> engine records the flag in `Entry.Flags.Draft` but still publishes the page
> unless a hook drops it. Keep unfinished pages out of the tree.

### Two-phase loading and extensions

The window between `Scan` and `Render` is where cross-file context goes. A
wikilink resolver, for example, is seeded from every page's title after the scan
and read while bodies render:

```go
package main

import (
	"context"
	"os"

	"github.com/jordanbrauer/hex/content"
)

func main() {
	loader := content.Loader{Source: os.DirFS("content")}

	pages, err := loader.Scan(context.Background())
	if err != nil {
		panic(err)
	}

	// Build a cross-file index from pages, then read it from an extension.
	pages, err = loader.Render(context.Background(), pages)
	if err != nil {
		panic(err)
	}

	_ = pages
}
```

`Loader` is the alias of `view.Loader`, so it exposes the full unified stage
seam: `BodyTransform` rewrites the post-frontmatter markdown before parsing on
each `Render` call (the seam [[Site hooks]]' `markdown.source` filter plugs
into), `HTMLTransform`, `TOCTransform`, and `PlainTextTransform` filter the
three independent artifacts, `Finalize` may replace a page, and `Rendered`
observes each finished page. Returning an error aborts the render.

The loader stores the current page's source path in the goldmark parser context.
An extension reads it with `content.PagePath(pc)`, which is how the site's
relative-markdown-link rewriter knows what `0007-lua-runtime-only.md` is
relative to. `content.ContextPath` is the context key itself.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Loader` | `Source`, `Include`, `Slug`, `Mark`, `BodyTransform`, `HTMLTransform`, `TOCTransform`, `PlainTextTransform`, `Finalize`, `Rendered` | Alias of `view.Loader`; `Source` is required. |
| `Scan` | `func (l *Loader) Scan(ctx context.Context) ([]Page, error)` | Frontmatter only; pages sorted by slug; duplicate slugs error. |
| `Render` | `func (l *Loader) Render(ctx context.Context, pages []Page) ([]Page, error)` | Fills HTML, PlainText, TOC through the shared pipeline. Call after `Scan`. |
| `Load` | `func (l *Loader) Load(ctx context.Context) ([]Page, error)` | `Scan` + `Render`. |
| `RenderInline` | `func (l *Loader) RenderInline(source string) (template.HTML, error)` | One markdown snippet, paragraph wrapper removed. Call after `Scan`. |
| `Unmarshal` | `func Unmarshal[T any](p Page, v *T) error` | Decodes `Page.Frontmatter` into your schema. |
| `PagePath` | `func PagePath(pc parser.Context) string` | The source path of the page being rendered, or `""`. |
| `ContextPath` | `parser.ContextKey` | The parser-context key `Render` stores the path under. |
| `Markdown` | struct | Alias of `view.Markdown`; `view.DefaultMarkdown()` returns the defaults. |
| `Page`, `Heading` | structs | Aliases of `view.Page` and `view.Heading`. |

A complete load:

```go
package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/jordanbrauer/hex/content"
)

type frontmatter struct {
	Title string   `yaml:"title"`
	Tags  []string `yaml:"tags"`
}

func main() {
	ld := content.Loader{
		Source: os.DirFS("content"),
		Include: func(path string) bool {
			return !strings.HasPrefix(path, "drafts/")
		},
		Mark: content.Markdown{GFM: true, Highlight: true},
	}

	pages, err := ld.Load(context.Background())
	if err != nil {
		panic(err)
	}

	page := pages[0]

	var fm frontmatter
	if err := content.Unmarshal(page, &fm); err != nil {
		panic(err)
	}

	fmt.Println(page.Slug, fm.Title, len(page.TOC), len(page.PlainText))

	html, err := ld.RenderInline("**bold** and `code`")
	if err != nil {
		panic(err)
	}

	fmt.Println(html)
}
```

## Provider

`hex/content/provider` reads markdown settings from the `content` namespace and
binds a `*content.Loader` under `"content"`:

```go
package main

import (
	"fmt"
	"os"

	contentprovider "github.com/jordanbrauer/hex/content/provider"
)

func main() {
	provider := &contentprovider.Provider{Source: os.DirFS("content")}

	fmt.Println(provider.Source != nil)
}
```

| Provider field | Meaning |
|---|---|
| `Source` | The content `fs.FS`. Required; an app knows whether its content is embedded or on disk. |
| `Include`, `Slug` | Optional path predicate and slug deriver, passed to the loader. |
| `Namespace` | Config namespace; defaults to `"content"`. |

The embedded defaults are the shared docs pipeline:

```toml
gfm = true
footnotes = true
definition_list = false
typographer = true
linkify = true
highlight = true
unsafe = false
```

In an app's config that file becomes the `content` namespace, so the same keys
are read as `content.gfm`, `content.highlight`, and so on. The provider builds
the loader in `Register`, so consumers can resolve it during their own
`Register`. It has no Boot or Shutdown work: a loader opens nothing.

The provider is for an app's own content loader. The `hex gen docs` command and
`hex gen docs --serve` preview do **not** use it: both resolve the unified docs
profile through `sitecfg.ResolveProfile`, reading `[markdown]` (and `[search]`)
from the content tree's `site.toml` so served and exported output agree. See
[[Site engine]] for the resolved profile and its config surfaces.

## Failure modes

Errors from the shared loader carry the `view:` package prefix because
`content` aliases `view`'s types; `content.Unmarshal` keeps the `content:`
prefix for its own error.

| Situation | Result |
|---|---|
| `Loader.Source` nil | `view: Loader.Source is required` |
| Unterminated frontmatter fence | `view: <path>: unterminated frontmatter fence` |
| Invalid YAML frontmatter | `view: <path>: frontmatter: …` |
| Non-mapping frontmatter root | `view: <path>: frontmatter: expected a YAML mapping, got …` |
| Two pages with one slug | `view: duplicate slug "/x" (a.md and b.md)` |
| `Render` before `Scan` | `view: Render called before Scan` |
| `RenderInline` before `Scan` | `view: RenderInline called before Scan` |
| `BodyTransform` returns an error | `view: transform <path>: …` |
| `HTMLTransform` returns an error | `view: transform html <path>: …` |
| `TOCTransform` returns an error | `view: transform toc <path>: …` |
| `PlainTextTransform` returns an error | `view: transform plaintext <path>: …` |
| `Finalize` or `Rendered` returns an error | `view: finalize <path>: …` or `view: rendered <path>: …` |
| `Unmarshal` sees invalid raw YAML | `content: unmarshal frontmatter of <path>: …` |
| A `Slug` override returns `""` | an empty slug; two such pages collide and fail the scan |
| Raw HTML with `Unsafe: false` | escaped, not an error |

## Threading and ownership

- A `Loader` is **not** safe for concurrent use. `Scan` builds the pipeline;
  `Render` reuses it and mutates the page slice. Use one loader per goroutine,
  or scan once and render pages serially.
- `Page` values are plain data. `Render` mutates the slice it is given, so pass
  copies if the scanned pages must survive.
- `Meta` and `Frontmatter` are the author's data. Do not mutate them in place if
  another consumer shares the page; `Unmarshal` copies into your target.
- `RenderInline` reuses the pipeline built by `Scan` and is safe to call after
  it, but not concurrently with `Render`.

## References

- GoDoc: [`hex/content`](https://pkg.go.dev/github.com/jordanbrauer/hex/content),
  [`hex/content/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/content/provider)
- ADR-0028 (`docs/adr/0028-unified-view-docs-pipeline.md`) — view owns the Page
  model, strict frontmatter parser, shared goldmark builder, and loader;
  `content` is a compatibility facade.
- ADR-0019 (`docs/adr/0019-hex-content.md`) — superseded by ADR-0028.
- ADR-0022 (`docs/adr/0022-wiki-engine-in-framework.md`) — the site engine,
  amended by ADR-0028.
- Tests: `content/content_test.go`, `content/provider/provider_test.go`,
  `view/loader_test.go`
- Related: [[Views]], [[Site engine]], [[Site hooks]], [[Configuration]],
  [[Providers]]
