---
title: Content
summary: "Load a tree of markdown files with YAML frontmatter from an fs.FS: the two-phase Scan/Render loader, untyped metadata, the goldmark pipeline, slugs, include filtering, and the provider."
aliases: [hex/content, content loader, markdown loader, frontmatter loader, content pipeline, content provider]
tags: [reference, content]
verified_until: 2027-06-08
infobox:
  package: "`hex/content`"
  provider: "`hex/content/provider`"
  config: "`content.*` ([[Configuration]])"
  related: "[[Site engine]], [[Views]], [[Providers]], [[Configuration]]"
---

# Content

`hex/content` loads a tree of markdown files with YAML frontmatter from an
`fs.FS` and yields presentation-ready `Page` values (ADR-0019,
`docs/adr/0019-hex-content.md`). It is the "Hugo reads your `content/`
directory" primitive: the loading half of a content site, not a CMS.

The package is deliberately **opinion-free**. It does not know what a tag,
alias, owner, or section is; it produces untyped metadata plus rendered HTML,
plaintext, and an outline. Typed interpretation is the caller's job (see
`content.Unmarshal`), and docs opinions such as wikilinks and callouts arrive as
caller-supplied goldmark extensions. [[Site engine|hex/site]] is the main
consumer: it adds the documentation model on top of this loader.

## When to use it

- To load markdown from an `embed.FS`, `os.DirFS`, or any other `fs.FS` into
  HTML, plaintext, and a table of contents.
- To keep frontmatter parsing and the markdown pipeline in one place while your
  application owns the frontmatter schema.
- To render a frontmatter value (an infobox row, a caption) through the same
  pipeline with `Loader.RenderInline`.
- In a hex app through `hex/content/provider`, which binds a configured
  `*content.Loader` under `"content"`.

Do not use it as a site generator, a CMS, or a wiki. Sections, tags, backlinks,
search, and routes are [[Site engine]] concerns. Do not use it to render
non-markdown templates either; that is [[Views]].

## The mental model

```text
fs.FS
  │
  ├─ Scan     walk *.md, split frontmatter, slug, sort, reject duplicate slugs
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
whole corpus before any body is parsed — that is the order [[Site
engine|hex/site]] uses.

## The page model

| `Page` field | Meaning |
|---|---|
| `Path` | The file's path inside the source FS, e.g. `guides/install.md`. |
| `Slug` | URL-ish identifier; default derivation is described below. |
| `Meta` | Parsed frontmatter, untyped (`map[string]any`). |
| `Frontmatter` | Raw YAML between the fences, for typed or order-preserving decodes. Nil when absent. |
| `HTML` | Rendered body (`template.HTML`); empty after `Scan`. |
| `PlainText` | Body with markup stripped; for search and MCP-style tools. |
| `TOC` | Headings in document order with their anchor IDs. |
| `Modified` | File modification time when the FS supplies one; `embed.FS` does not. |

`TOC` entries are `content.Heading{Level, ID, Text}`. IDs are goldmark's
auto-heading IDs, so they match the `id` attributes in `HTML`. `PlainText`
preserves line breaks and includes code-span text, which is what makes it a
useful search body.

### Frontmatter

A page may open with a `---` fence, YAML, then a closing `---` fence. The fence
must start at the beginning of the file (leading blank lines are ignored) and
the opening fence must end its own line; `---x` is body text. An unterminated
fence is an error, as is invalid YAML. A file with no frontmatter scans with an
empty `Meta` map and a nil `Frontmatter`.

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
zero value. It never sees the body.

### Markdown pipeline

`content.Markdown` configures goldmark:

| Field | Effect | Provider default |
|---|---|---|
| `GFM` | Tables, strikethrough, task lists, autolinks. | on |
| `Footnotes` | `[^1]`-style footnotes. | on |
| `DefinitionList` | Definition lists. | off |
| `Typographer` | Smart quotes, dashes, ellipses. | on |
| `Linkify` | Bare URLs become links. | on |
| `Highlight` | Chroma highlighting, class-based output. | on |
| `Unsafe` | Pass raw HTML through instead of escaping it. | off |
| `Extensions` | Caller-supplied `goldmark.Extender`s, applied after the built-ins. | none |

The **zero value** is a minimal, safe pipeline: CommonMark only, raw HTML
escaped, no extensions. The docs-friendly defaults above live in the provider's
embedded config, so setting fields by hand means setting all of them.

`Highlight` produces `class="chroma …"` markup and ships no CSS. The site's
stylesheet owns the colors. `Unsafe` is the one flag to think about: turning it
on trusts authored HTML verbatim.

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

The loader stores the current page's source path in the goldmark parser context.
An extension reads it with `content.PagePath(pc)`, which is how the site's
relative-markdown-link rewriter knows what `0007-lua-runtime-only.md` is
relative to. `content.ContextPath` is the context key itself, for extensions
that need to set or inspect it.

`BodyTransform`, when set on the loader, rewrites the post-frontmatter markdown
before parsing on each `Render` call. It is the seam [[Site hooks]]'
`markdown.source` filter plugs into. Returning an error aborts the render.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Loader` | `Source`, `Include`, `Slug`, `Mark`, `BodyTransform` | `Source` is required; the rest are optional. |
| `Scan` | `func (l *Loader) Scan(ctx context.Context) ([]Page, error)` | Frontmatter only; pages sorted by slug; duplicate slugs error. |
| `Render` | `func (l *Loader) Render(ctx context.Context, pages []Page) ([]Page, error)` | Fills HTML, PlainText, TOC. Call after `Scan`. |
| `Load` | `func (l *Loader) Load(ctx context.Context) ([]Page, error)` | `Scan` + `Render`. |
| `RenderInline` | `func (l *Loader) RenderInline(source string) (template.HTML, error)` | One markdown snippet, paragraph wrapper removed. Call after `Scan`. |
| `Unmarshal` | `func Unmarshal[T any](p Page, v *T) error` | Decodes `Page.Frontmatter` into your schema. |
| `PagePath` | `func PagePath(pc parser.Context) string` | The source path of the page being rendered, or `""`. |
| `ContextPath` | `parser.ContextKey` | The parser-context key `Render` stores the path under (created with `parser.NewContextKey()`). |
| `Markdown` | struct | The goldmark pipeline configuration. |
| `Page`, `Heading` | structs | The loaded page and one outline item. |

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

The embedded defaults are the docs pipeline:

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

The `hex gen docs` command does **not** use this provider when it writes the
static artifact. It builds its own `content.Loader` through `site.Build` and
resolves the pipeline from the content tree's `site.toml [markdown]` table (see
[[Site engine]]). The `hex gen docs --serve` preview is the exception: it boots
`site/provider`, so it follows the provider's `content` config namespace and
ignores the content tree's `[markdown]`/`[search]` overrides. Both paths apply
the same defaults; the difference is where the overrides live.

## Failure modes

| Situation | Result |
|---|---|
| `Loader.Source` nil | `content: Loader.Source is required` |
| Unterminated frontmatter fence | `content: <path>: unterminated frontmatter fence` |
| Invalid YAML frontmatter | `content: <path>: frontmatter: …` |
| Two pages with one slug | `content: duplicate slug "/x" (a.md and b.md)` |
| `Render` before `Scan` | `content: Render called before Scan` |
| `RenderInline` before `Scan` | `content: RenderInline called before Scan` |
| `BodyTransform` returns an error | `content: transform <path>: …` |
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
- ADR-0019 (`docs/adr/0019-hex-content.md`) — the loader, its untyped metadata,
  and the extension seam.
- ADR-0022 (`docs/adr/0022-wiki-engine-in-framework.md`) — the site engine that
  consumes this package.
- Tests: `content/content_test.go`, `content/provider/provider_test.go`
- Related: [[Site engine]], [[Views]], [[Configuration]], [[Providers]]
