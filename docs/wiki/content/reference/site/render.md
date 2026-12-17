---
title: Site rendering and themes
summary: "The renderer's view models, the theme contract (templates, tokens, assets, funcs), the page-template names a theme supplies, the optional API docs page, and the search-index and graph payloads."
aliases: [hex/site/render, hex/site/theme, site theme, themes, theme tokens, site renderer, template contract, site templates]
tags: [reference, site]
verified_until: 2027-06-08
infobox:
  package: "`hex/site/render`, `hex/site/theme`"
  provider: "`hex/site/provider`"
  related: "[[Site engine]], [[Site hooks]], [[Views]], [[Assets]], [[Model HTTP and OpenAPI]]"
---

# Site rendering and themes

`hex/site/render` turns a built [[Site engine|site]] into HTML through a theme,
and `hex/site/theme` defines what a theme is. The renderer owns the view models,
the parsed template set, and the JSON payloads a site serves or exports. It is
handler-free: `hex/site/provider` and `hex gen docs` (build and preview) call the
same methods, so served and exported pages cannot drift.

A theme is an `fs.FS` (embed-friendly) plus design tokens and template
functions, and themes are **overlayable**: a brand layer can override a subset
and inherit the rest. The framework ships no theme, CSS, or JavaScript — the
application owns the presentation layer (ADR-0023,
`docs/adr/0023-frontend-is-generator-scaffolding.md`). Rendering goes through
[[Views]] (`hex/view`): `theme.ViewBundle` adapts the theme into a `view.Bundle`
and the renderer builds the engine with `view.NewBundle`, the same
engine-construction seam `hex/view/provider` uses, so plain templates and
Jade/Pug sources coexist without a second option list. Every page renders with
an explicit `map[string]any` root (no reflection) whose keys mirror the
view-model fields described below.

## When to use it

- In a hex app, register `hex/site/provider` with a `theme.Theme` and let it
  mount the rendered routes.
- With the CLI, `hex gen docs --serve` renders live and `hex gen docs` writes
  the same output as files.
- Directly, when you want pages or payloads without the provider's routes:
  `render.New(site, render.Options{Theme: th})` then call `Index`, `Entry`, or
  `SearchIndexJSON`.
- To brand an existing theme: load it with `theme.FromDirectory` and overlay
  your own layer with `theme.Overlay`.
- For a worked theme — tokens, partials, per-section layouts, and a built
  frontend — see [[Build and style a docs site]].

Do not use the renderer as a general template engine for arbitrary HTML. It is
a site page renderer: it owns the page list, the URL policy, and the JSON
artifacts. A one-off page belongs in an app handler; a reusable partial belongs
in the theme.

## The mental model

```text
site.Site ──┐
            ├──► render.New ──► Renderer ──► Index / Entry / Section / Tag /
theme.Theme ┘         │                      Tags / Lexicon / Stats / Search
                      │                      NotFound / ServerError
                      ├──► SearchIndexJSON    browser palette payload
                      └──► Graph / GraphJSON  graph.json and GET /api/graph
```

A `Renderer` is immutable after `New` and safe for concurrent use. It resolves
the current `site.Site` at construction, which is why the provider builds a
**new renderer with each snapshot** and swaps the pair on reload.

## The theme contract

A theme directory looks like this:

```text
theme/
  theme.toml        optional: [theme] name, [tokens] …
  templates/        required: pages, partials/ by convention, plus optional
                    .lua/.tl/.fnl template scripts beside them at any depth
  assets/           optional: static files served under the asset prefix (default /assets/)
```

`theme.FromDirectory(fsys)` loads that layout. `theme.FromFS(templates, assets,
opts...)` builds one from two filesystems you already have; `WithName`,
`WithTokens`, and `WithFuncs` are its options. `theme.Overlay(base, layers...)`
composites themes: later layers override earlier layers file-by-file, and token
and function keys merge with later layers winning. The merged theme's `Name()`
comes from the highest-priority layer.

The `theme.Theme` interface has five methods:

| Method | Meaning |
|---|---|
| `Name() string` | Theme identifier. |
| `Templates() fs.FS` | Template root: page templates and `partials/`. |
| `Assets() fs.FS` | Static asset root served under the configured asset prefix (default `/assets/`); may be nil. |
| `Tokens() Tokens` | Design tokens rendered inline as CSS variables. |
| `Funcs() template.FuncMap` | Extra template functions. |

### Tokens

`theme.toml`'s `[tokens]` table uses the same kebab-case names `Tokens.CSS`
emits. Recognised keys map to typed fields; unrecognised keys become custom
tokens.

```toml
[theme]
name = "hex-docs"

[tokens]
color-bg = "#ffffff"
color-surface = "#f7f7f8"
color-text = "#16181d"
color-muted = "#6b7280"
color-accent = "#3056d3"
color-accent-text = "#ffffff"
color-border = "#e5e7eb"
font-sans = "system-ui, sans-serif"
font-mono = "ui-monospace, monospace"
radius = "6px"
gap = "1rem"
max-width = "46rem"
```

`Tokens.CSS()` renders only the fields that are set, as a `:root{ --hex-…: … }`
block. Custom keys become `--hex-custom-<key>`. `BaseView.Tokens` carries the
block so a theme can inline it in `<head>`; the docs theme does exactly that.

An overlay merges tokens field-by-field: a brand layer that sets only
`color-accent` keeps every other value from the base layer. It also merges
`Custom` keys and template functions, with the later layer winning.

```go
package main

import (
	"context"
	"os"

	"github.com/jordanbrauer/hex/site"
	"github.com/jordanbrauer/hex/site/render"
	"github.com/jordanbrauer/hex/site/theme"
)

func main() {
	base, err := theme.FromDirectory(os.DirFS("theme"))
	if err != nil {
		panic(err)
	}

	brand, err := theme.FromDirectory(os.DirFS("brand"))
	if err != nil {
		panic(err)
	}

	th := theme.Overlay(base, brand)

	built, err := site.Build(context.Background(), site.Options{
		Source:   os.DirFS("content"),
		Sections: []site.Section{{Name: "guides", Prefix: "/guides/", Title: "Guides"}},
		Info:     site.SiteInfo{Title: "Docs"},
	})
	if err != nil {
		panic(err)
	}

	defer built.Close()

	r, err := render.New(built, render.Options{Theme: th, StaticURLs: true})
	if err != nil {
		panic(err)
	}

	if err := r.Entry(os.Stdout, built.Entry("/guides/getting-started")); err != nil {
		panic(err)
	}
}
```

### Template functions

The renderer merges its own functions with the theme's. A theme may override any
of them by declaring the same key in `WithFuncs` or its `Funcs()`.
`jade.RuntimeFuncMap()` supplies the Pug/Jade compiler helpers and sits under
those layers through `jade.MergeFuncs`, and the theme's directory-scope
template scripts overlay the root FuncMap and map data through the same
`view.Bundle`; see [[Lua template scripts]].

| Function | Signature | Meaning |
|---|---|---|
| `asset` | `func(string) string` | Resolves an asset name to a URL. `Options.Asset` supplies the resolved resolver; nil uses `asset.URLFunc(nil, Options.AssetPrefix)`, so `hex/asset` owns the default prefix and manifest rules. |
| `slugify` | `func(string) string` | `site.Slugify`: the tag/anchor slug form. |
| `verificationLabel` | `func(site.Verification) string` | "Verified Jan 2026", "Expired Jan 2026", or "Unverified". |
| `sectionURL` | `func(string) string` | A section name's prefix, or `/` when unknown. |

The provider and the docs profile pass `asset.URLFunc(resolvedAssets,
resolvedPrefix)` as `Options.Asset` whenever they resolved an asset set — the
resolved set's prefix wins over an explicit prefix, which wins over
`asset.DefaultPrefix` — so a manifest entry resolves to its hashed file and
anything else falls through to the plain name. `site/render` no longer
hard-codes a `/assets/` fallback; the prefix always comes from the resolved
asset set, `Options.AssetPrefix`, or `asset.DefaultPrefix`. See [[Assets]] for
the serving side and [[Site engine]] for the resolution precedence.

## Page templates

A theme supplies one template per page. The renderer looks the name up on each
call, and `Renderer.HasPage(name)` reports whether it exists — which is how the
provider and the static export decide whether an optional page is available.

| Template | Renderer method | View |
|---|---|---|
| `index` | `Index` | `IndexView` — `Stats`, `Sections`. |
| `entry` | `Entry` | `EntryView` — `Entry`, `Verification`. |
| `section` | `Section` | `SectionPageView` — `Section`, `Entries`. |
| `tag` | `Tag` | `TagPageView` — `Tag`, `Entries`. |
| `tags` | `Tags` | `TagsPageView` — `Tags`. |
| `lexicon` | `Lexicon` | `LexiconPageView` — `Lexicon`. |
| `stats` | `Stats` | `StatsPageView` — `Stats`, `Freshness`. |
| `search` | `Search` | `SearchPageView` — `Query`, `Hits`. |
| `api` | `API` | `APIPageView` — `BaseView` with `API` (when `[api] spec` is configured). |
| `partials/search-results` | `SearchFragment` | `SearchPageView` for an htmx request. |
| `notfound` | `NotFound` | `BaseView`. |
| `500` | `ServerError` | `ServerErrorView` — `Status`. |

Every view embeds `BaseView`, and every page receives an explicitly
constructed `map[string]any` root whose keys mirror the exported view-model
fields:

| Field | Meaning |
|---|---|
| `Title` | Page title for `<title>`. |
| `Site` | `site.SiteInfo` (`Title`, `Description`, `GitHubURL`). |
| `Tokens` | `template.CSS` with the theme's `:root` block. |
| `NavSections` | Configured sections, in declaration order. |
| `API` | `site.API` (`Enabled`, `SpecURL`, local `Spec` bytes, `SpecName`); zero unless `[api] spec` is configured and the theme supplies an `api` template. Themes show the optional API nav link with `{{if .API.Enabled}}`. |

`EntryView` adds the entry and its `site.Verification` at request time (`Entry`,
`Verification`); `IndexView` adds `Stats` and `Sections`; `SectionPageView`,
`TagPageView`, and `SearchPageView` add their page keys; `StatsPageView` adds
`Stats` and `Freshness` (pre-rendered at the renderer's default width, so the
theme needs no width argument); `ServerErrorView.Status` carries the HTTP
status. Nested values stay the typed domain values, so existing field access
such as `.Entry.Title` and `.Site.Title` is unchanged. The renderer does the
mapping explicitly with no reflection, and directory-scope template script
values merge into the same root map without changing the data model. See
[[Views]] for the map-root versus struct rule and [[Lua template scripts]] for
the scripts themselves.

The `stats` page is **optional**: a theme without a `stats` template leaves the
route answering 404 with the themed not-found page (never a 500) and adds no
stats node to the link graph. The page is the theme's to supply; the route is
the provider's.

The `api` page is optional in the same way: it renders only when `[api] spec` is
configured and the theme supplies an `api` template; the page fetches the
OpenAPI document client-side from `API.SpecURL` through the site-owned frontend
bundle. See [[Site engine]] and [[Build and style a docs site]].

Templates are parsed through [[Views]]'s `view.NewBundle` over the theme's
merged overlay FS, with `.html` and `.gotmpl` extensions plus `.pug` (canonical)
and `.jade` (alias) preprocessors (`theme.ViewBundle` supplies them). Those
preprocessors are bound to an FS-aware jade compiler over the same merged
overlay, so Pug/Jade `include` and `extends` resolve through the theme's
overlay precedence. A theme overrides a page by shipping the same base name in
either syntax. Before parsing, the renderer loads
any `.lua`, `.tl`, or `.fnl` template scripts from that same merged overlay FS
through `hex/view/lua`; a brand overlay can override or shadow a script just
like a template, and the renderer closes its pooled Lua states on reload or
shutdown. A `partials/` directory is a convention, not a requirement: the search
page's htmx fragment is the one partial the renderer names itself. See
[[Lua template scripts]].

## API

| Symbol | Signature | Notes |
|---|---|---|
| `New` | `func New(s *site.Site, opts Options) (*Renderer, error)` | Parses the theme and validates `Options.Theme`. |
| `Close` | `func (r *Renderer) Close() error` | Releases pooled Lua states owned by the theme's template scripts; safe to call twice. |
| `Index`, `Entry`, `Section`, `Tag`, `Tags`, `Lexicon`, `Stats`, `Search`, `SearchFragment`, `NotFound`, `ServerError` | `(w io.Writer, …) error` | Render one page into a writer. |
| `API` | `func (r *Renderer) API(w io.Writer) error` | Render the optional API docs page (requires `[api] spec` and an `api` template). |
| `HasPage` | `func (r *Renderer) HasPage(name string) bool` | Whether the theme defines a page template. |
| `SearchIndexJSON` | `func (r *Renderer) SearchIndexJSON() ([]byte, error)` | The browser search payload. |
| `Graph`, `GraphJSON` | `Graph() site.Graph`, `GraphJSON() ([]byte, error)` | The corpus graph, extended with renderable non-content routes. |
| `EntriesSortedByTitle` | `func (r *Renderer) EntriesSortedByTitle() []*site.Entry` | The render order, for static builds. |
| `Options` | `Theme`, `Asset`, `AssetPrefix`, `Now`, `StaticURLs`, `IndexBudget` | `Theme` is required; `Asset` is the resolved URL resolver (nil uses `asset.URLFunc(nil, AssetPrefix)`); `AssetPrefix` is the fallback prefix; `Now` overrides freshness time; `StaticURLs` picks directory-style URLs; `IndexBudget` caps the search payload. |
| `StatsPage`, `StatsSlug` | `"stats"`, `"/stats"` | The optional stats page's template name and route. |
| `APIPage`, `APISlug` | `"api"`, `"/api"` | The optional API docs page's template name and route. |

`Options.Asset` is a function, not a filesystem: the wiring layer resolves the
asset set and prefix once through `hex/asset` and passes the resulting URL
function. `Options.IndexBudget <= 0` uses the 256 KiB default;
`Options.StaticURLs` is false for a served site (slugs are URLs) and true for a
static export (pages live at `<slug>/index.html`).

## Search-index payload

`SearchIndexJSON` is what the browser-side palette loads. It is **not** the
server-side `hex/search` index; it is a JSON document built from entries:

```json
{"docs":[{"id":"/guides/getting-started","url":"/guides/getting-started/","title":"Getting started","summary":"Install hex and scaffold a project.","tags":"guides|install","body":"Getting started …"}]}
```

| Field | Meaning |
|---|---|
| `id` | Page slug. |
| `url` | Slug when served; directory-style (`/guides/x/`) when exported. |
| `title`, `summary`, `aliases`, `tags`, `infobox` | Searchable display data, flattened to text where needed. |
| `body` | Plaintext body, capped at 1200 bytes per document. |

Only content entries are indexed. Provider-owned routes such as `/stats` are not
pages in the corpus and never get a document. Documents are added in title order
until the encoded payload would exceed the byte budget; the document that
overflows is dropped, so the artifact stays within budget rather than growing
unboundedly.

## Graph payload

`Renderer.Graph()` starts from `Site.Graph()` and adds the pages the renderer
can serve but the corpus does not contain. That is `/stats`, added only when the
theme supplies the `stats` template — the same guard that decides whether a
static build writes `stats/index.html` — and `/api`, added only when `[api] spec`
is configured and the theme supplies an `api` template. Extra nodes never gain
edges, and a route slug that collides with an entry keeps the entry's node, so
every node is a page a visitor can reach. `GraphJSON` encodes the result; the static
build and `GET /api/graph` both call it, so the artifact and the route cannot
drift (see [[Site engine]]).

## Failure modes

| Situation | Result |
|---|---|
| `Options.Theme` nil | `render: Options.Theme is required` |
| Theme parse error | `render: parse templates: …` |
| Theme template script fails to load | `render: load template scripts: …` naming the script path |
| Theme has no `templates/` directory | `theme: … (a theme directory needs a templates/ dir)` |
| Render a page whose template is missing | `render: execute <name>: …` |
| Call `Stats` without a `stats` template | error and nothing written; the provider checks `HasPage` first |
| Call `API` without a configured spec or an `api` template | error and nothing written; the provider checks `API.Enabled` and `HasPage` first |
| Call `ServerError` without a `500` template | error; the provider keeps the server's default handler |
| `theme.toml` is malformed | `theme: parse theme.toml: …` |
| Theme assets path missing | no asset handler; asset URLs under the configured prefix 404 |

## Threading and ownership

- A `Renderer` is immutable after `New`; render pages concurrently from one
  renderer, not from a writer shared between goroutines.
- The renderer reads the `site.Site` it was built with. To pick up new content,
  build a new site and renderer and swap them — that is what the provider's
  reload does.
- Template scripts load once per renderer build and borrow pooled Lua states
  per function call, so concurrent renders are safe; `Close` waits for active
  calls before releasing the pools. See [[Lua template scripts]] for the
  per-state mutable-state caveat.
- The theme's filesystems are read-only by contract. The renderer never writes
  to them, and the static export copies assets out.
- `Options.Now` is for tests and reproducible builds; the provider leaves it nil.
- `WithFuncs`/`Funcs` functions must be safe for concurrent template execution.
  A function that mutates shared state is a data race.

## References

- GoDoc:
  [`hex/site/render`](https://pkg.go.dev/github.com/jordanbrauer/hex/site/render),
  [`hex/site/theme`](https://pkg.go.dev/github.com/jordanbrauer/hex/site/theme)
- ADR-0022 (`docs/adr/0022-wiki-engine-in-framework.md`) — the engine and its
  theme boundary.
- ADR-0023 (`docs/adr/0023-frontend-is-generator-scaffolding.md`) — the
  framework embeds no theme or frontend.
- ADR-0028 (`docs/adr/0028-unified-view-docs-pipeline.md`) — themes and the
  renderer build through the shared view bundle seam; asset ownership and
  map-root page data are settled there.
- `decision-9` — theme rendering goes through `hex/view`, the template engine
  the renderer builds on; see [[Views]].
- Tests: `site/render/render_test.go`, `site/theme/theme_test.go`,
  `site/theme/fromdir_test.go`, `view/bundle_test.go`
- Related: [[Site engine]], [[Site hooks]], [[Views]], [[Lua template scripts]],
  [[Assets]], [[HTTP server]]
