---
title: Site engine
summary: "Build an immutable, cross-linked documentation site from view pages: the entry model, sections, tags, lexicon, graph, stats, search index, unified docs profile, config surfaces, the optional API docs tab, routes, and static export."
aliases: [hex/site, site engine, docs engine, documentation site, wiki engine, gen docs, gen docs serve, site build, site serve, site model]
tags: [reference, site]
verified_until: 2027-06-08
infobox:
  package: "`hex/site`"
  provider: "`hex/site/provider`"
  config: "`site.*`, plus the content tree's `site.toml`"
  related: "[[Views]], [[Content]], [[Search]], [[Site rendering and themes]], [[Site hooks]], [[MCP]], [[Model HTTP and OpenAPI]]"
---

# Site engine

`hex/site` turns a tree of markdown pages into a queryable documentation site:
entries, sections, tags, an A–Z lexicon, the wikilink graph, corpus stats, and a
fulltext index. It is the framework's docs engine (ADR-0022,
`docs/adr/0022-wiki-engine-in-framework.md`) and a docs profile over [[Views]]'s
page pipeline (ADR-0028, `docs/adr/0028-unified-view-docs-pipeline.md`).

The docs pipeline is a **mechanism, not a repository directory convention**.
`hex gen docs` defaults such as `docs/wiki/content` and `dist/wiki` are
convenience defaults; the pipeline accepts any content directory or `fs.FS`,
theme, asset directory, script source, and output path. No pipeline code
special-cases `docs/`, `docs/wiki`, `dist/wiki`, or `docs/man`; `docs/man` stays
exclusively `hex gen man` output and is not a content or profile input.

The package **produces data, not routes**. A built `site.Site` is immutable
in-memory data; `hex/site/provider` mounts it on [[HTTP server|hex/web]], and the
`hex gen docs` CLI command exports the same data as static files. Page loading,
strict frontmatter parsing, Markdown rendering, and template bundles come from
[[Views]] (the [[Content]] package re-exports the loader as a compatibility
facade); indexing comes from [[Search]]. What this package adds is the
documentation opinion — entries, sections, tags, backlinks, freshness, and the
link graph — plus wikilink and callout extenders over view's Markdown builder,
and the hooks/Lua blocks mapped onto view's page stages.

## When to use it

- To ship a documentation site from an app: embed a content tree and a theme,
  register `hex/site/provider`, and let it mount the pages.
- To reuse the model without its routes: call `site.Build` directly and read
  entries, tags, stats, or search from memory in your own handler or CLI.
- To script or extend a build: register [[Site hooks]] from Go or Lua.
- To use the CLI: `hex gen docs --serve` for a live site, `hex gen docs` for
  a static export ([[hex gen]]). Neither needs a hex application of its own;
  [[Build and style a docs site]] walks the whole path from a content tree to a
  themed, searchable artifact.

Do not use it as a CMS. There is no authoring UI, no write path, and no
workflow; the content tree is the source of truth. Do not look for a bundled
theme or frontend either: the framework embeds no content, CSS, or JavaScript
(ADR-0023, `docs/adr/0023-frontend-is-generator-scaffolding.md`), so a project
supplies its own theme and built frontend.

## The mental model

```text
content FS (embed.FS, os.DirFS, …)
  │
  ├─ view.Loader.Scan           frontmatter only, one view.Page per .md file
  │     └─ decode entries       title, summary, tags, owner, infobox, flags
  │           └─ Resolver.Add   every title, alias, slug, and slug tail
  │
  ├─ view.Loader.Render         bodies: HTML, plaintext, TOC
  │     └─ site extenders       wikilinks, callouts, relative-link rewrite
  │           └─ Lua blocks + entry.finalized + page.rendered hooks
  │
  └─ indexes
        tags, lexicon, backlinks, stats, search.Index
              │
              └─ Site (immutable) ──► site/render ──► HTML
                                   ├─ provider ──► routes + MCP tools
                                   └─ CLI ───────► static files
```

The build is **two-phase** for a reason: every page's frontmatter is known
before any body renders, so `[[wikilinks]]` resolve across the whole corpus.
Entries are then sorted by title (case-insensitively), the published order can
be filtered by a hook, backlinks are inverted from outgoing links, and the
indexes are computed once.

## The entry model

`site.Entry` is one rendered, indexed page:

| Field | Meaning |
|---|---|
| `Slug` | URL, e.g. `/guides/getting-started`. |
| `Title` | Frontmatter title, or a humanized slug tail. |
| `Summary` | Frontmatter summary. |
| `Section` | The section whose prefix best matches the slug (zero when none). |
| `Meta` | Decoded frontmatter (`Frontmatter`). |
| `Flags` | Derived page state; today only `Draft`. |
| `SourcePath` | The file's path inside the content FS. |
| `HTML` | Rendered body. |
| `Text` | Plaintext body, used for search and MCP tools. |
| `TOC` | Headings with their anchor IDs. |
| `Outgoing` | Resolved wikilink target slugs, deduplicated. |
| `Missing` | Unresolved wikilink literals (red links), deduplicated. |
| `Backlinks` | Pages linking here, sorted by title. |
| `Infobox` | Rendered metadata card rows. |
| `WordCount`, `ReadMinutes` | Body size; reading time is 225 words/minute, minimum 1. |

The frontmatter keys the engine interprets:

| Key | Type | Effect |
|---|---|---|
| `title` | string | Page title, heading, index label, wikilink target. |
| `summary` | string | Index, search, and palette description. |
| `aliases` | list of strings | Extra wikilink/search names; a name, never a route. |
| `redirect_from` | list of route paths | Retired URLs that permanently redirect to this page; see [Redirects for moved pages](#redirects-for-moved-pages). |
| `tags` | list of strings | Cross-cutting labels; display casing is preserved. |
| `owner` | string | CODEOWNERS-style `@user` or `@org/team`; feeds stats. |
| `verified_until` | `YYYY-MM-DD` | Freshness date; an unparseable value is treated as unverified. |
| `infobox` | ordered mapping | Metadata card; values render as markdown with wikilinks. |
| `draft` | bool | Sets `Flags.Draft`; it does **not** hide the page. |
| anything else | any | Preserved in `Meta.Extra` for hooks and app code. |

`draft: true` is metadata only. The page pipeline has no opinion about it and
the site engine publishes every scanned page unless an `entry.include` hook
returns false. This site's build configures no hooks, so a draft page still
publishes. Keep work-in-progress out of the tree instead of relying on the flag.

Frontmatter syntax is parsed by view's strict parser before the site decodes
these typed keys: an unterminated fence, invalid YAML, or a non-mapping root
fails the build naming the source path, just as it does for app view pages and
the [[Content]] facade.

### Sections

A `site.Section` is a top-level namespace with three fields: `Name` (the
identifier), `Prefix` (the slug prefix that assigns entries), and `Title` (the
display name), e.g. `site.Section{Name: "guides", Prefix: "/guides/", Title: "Guides"}`.
An entry belongs
to the section with the longest matching prefix. A section with the prefix `/`
is the root fallback: it owns top-level pages without capturing anything a more
specific prefix claims. No match means the entry has no section.

The CLI derives sections from the content tree's first-level directories when
the tree's `site.toml` declares none. Directories starting with `.` or `_` are
skipped, and `sitecfg.Humanize` turns a directory name into its title (keeping
acronyms such as `ADR`, `MCP`, `CLI`, and `HTTP` uppercase).

### Slugs, tags, and the lexicon

Slugs come from [[Views]]'s page loader (re-exported by [[Content]]): the path
minus its extension, lowercased, spaces to hyphens, rooted with `/`. Duplicate
slugs fail the scan. The CLI does not override the deriver.

Tags are aggregated by `site.Slugify` (lowercase alphanumerics with single
hyphens). Authored casing survives on `Tag.Display`; `Tag.Slug` is the slugified
form (`internal-platform`), served at `/tag/internal-platform`. The first page
that introduces a tag's
slug fixes its display casing, a tag that slugifies to nothing is dropped, and
`Site.TagEntries` accepts either the display name or the slug. `Site.Tags()`
returns summaries sorted by display name.

The lexicon groups entries by the uppercased first rune of the title. `A`–`Z`
are buckets, everything else lands in `#`; the parallel `Nav` covers every
letter so a theme can dim empty ones. Groups contain only non-empty buckets.

### Wikilinks, backlinks, and the graph

`[[Target]]` and `[[Target|display]]` resolve against a page's title, every
alias, its full slug, and the slug's final segment. Matching normalizes case and
collapses `-`, `_`, and spaces, so `Connection-Account`, `connection_account`,
and `Connection Account` are one target. The first registration of a key wins,
and pages are added in scan order.

- A resolved link becomes an anchor and is recorded in `Outgoing`.
- An unresolved link renders as a muted span and is recorded in `Missing`.
- `Backlinks` is the inverse of `Outgoing`, with self-links dropped and each
  list sorted by title.

Plain relative markdown links are rewritten too: `[ADR-0007](0007-lua-runtime-only.md)`
becomes the target page's slug when the target exists in the corpus. Absolute
URLs, root-relative links, and unknown targets are left alone; fragments are
preserved. Callouts come from `> [!NOTE]`, `> [!TIP]`, and `> [!WARNING]`
blockquotes. Only `NOTE`, `TIP`, and `WARNING` are variants the theme colours;
the extension parses any `[!TYPE]` marker.

`Site.Graph()` exposes the graph as nodes and directed links. Every entry is a
node; every resolved wikilink is a link. Red links are never edges — they are
the "wanted targets" in `Stats`. Extra, non-content routes are added by the
serving layer through `Graph.WithNodes` (see [[Site rendering and themes]]), so
`graph.json` and `GET /api/graph` stay identical.

### Redirects for moved pages

A moved page keeps its old URLs through `redirect_from`, a list of retired
routes declared on the page that replaced them:

```yaml
---
title: Install
redirect_from: ["/install", "/guides/legacy-install"]
---
```

Redirect sources are **URLs, not names**. They never enter the wikilink
resolver and never appear in entries, tags, the lexicon, stats, the search
index, or the link graph: a redirect is routing metadata, not content. A
`redirect_from` list replaced by an `entry.frontmatter` or `entry.finalized`
hook (including through the Lua `page_meta` bridge) is validated in the same
pass; a hook that leaves the field untouched preserves the authored list.

Sources and targets are normalized routes (`site.NormalizeRedirectPath`):
whitespace trimmed, a leading `/` added, duplicate and trailing slashes cleaned
(`install/quickstart/` is `/install/quickstart`). The build rejects a
declaration when:

- the source is empty, the site root, or carries a file extension (sources are
extensionless route paths, and the static export writes directory-style
artifacts);
- the source is a reserved route the engine owns — `/`, `/search`, `/tags`,
`/tag` and `/tag/<slug>`, `/lexicon`, `/stats`, and the configured asset tree
(`/assets/…` by default, or the resolved `AssetPrefix`) — or a route the
static build writes (`/404.html`, `/graph.json`) or the server serves
(`/search-index.json`, `/api/graph`);
- the source equals an entry's slug or a section landing route (`/guides` for
the `/guides/` section);
- two pages declare the same source;
- the source is its own target (a self-redirect);
- the target is not a published entry or a configured section.

The target is normally the declaring entry's own slug. For a move that cannot
live on the target entry — typically a section landing page or a generated
page — declare it in `site.toml` with `[[redirects]]`:

```toml
[[redirects]]
from = "/install"
to = "/guides/install"

[[redirects]]
from = "/old-guides"
to = "/guides/"
```

Both `from` and `to` are route paths; configuration declarations go through the
same normalization, collision, reserved-route, and target checks as frontmatter
`redirect_from`. The content tree's `site.toml` feeds `hex gen docs` and
`hex gen docs --serve`; the `site` config namespace's `[[redirects]]` feeds
`hex/site/provider`. In code, `Options.Redirects` (and the provider/export
pass-throughs, `Provider.Redirects` and `Options.Redirects`) declares the same
mappings:

```go
built, err := site.Build(ctx, site.Options{
	Source:    contentFS,
	Redirects: []site.Redirect{{From: "/install", To: "/guides/"}},
})
```

`Site.Redirects()` lists the validated mappings sorted by source route, and
`Site.Redirect("/install/")` resolves one (normalizing the request first).
Because a target must resolve to a route the site serves, a redirect can never
point off-site. The same declarations drive serving and export for an app that
builds the site in code: `site/provider.Provider.Redirects` and the provider's
`[[redirects]]` config feed the served routes, while
`site/export.Options.Redirects` and the content tree's `[[redirects]]` feed the
static artifact.

- **Serve**: a request for a source that no page or section owns answers
`301 Moved Permanently` with the target in `Location` (a section target keeps
its trailing slash; an entry target is the bare slug, matching every other
served URL); the query string carries over. 301 is the documented choice —
documentation pages are GET-only, so method preservation (308) buys nothing.
Pages and sections are resolved before redirects, and the build rejects a
collision, so a redirect can never shadow content.
- **Static export**: the source becomes `<source>/index.html`, a standalone
document with a `<meta http-equiv="refresh">` redirect, a
`<link rel="canonical">` to the target, and
`<meta name="robots" content="noindex">`. It carries no theme chrome and is
never a search, graph, lexicon, or stats document. Targets use the artifact's
directory-style URLs (`/guides/install/`).

### Stats and freshness

`Site.Stats()` is computed once at build time:

| Field | Meaning |
|---|---|
| `Entries`, `Tags` | Corpus size. |
| `CrossLinks` | Total resolved wikilinks. |
| `DeadLinks` | Total unresolved wikilinks. |
| `WantedTargets` | Sorted, deduplicated unresolved literals. |
| `Verified`, `Expired`, `Unverified` | Freshness distribution from `verified_until`. |
| `ExpiredEntries` | Expired pages with `DaysStale` (minimum 1), newest expiry first. |
| `TopOwners` | Up to five owners, most pages first, ties by handle. |
| `AuthorCount` | Distinct owner handles. |

`site.VerificationFor(until, now)` and `Site.EntryVerification` resolve one
page's state (`VerificationStateVerified`, `Expired`, or `Unverified`). The
state's `String()` is the CSS class suffix a theme styles. `Stats.FreshnessPct`
is the verified share of the corpus, and `Stats.MakeFreshnessBar(width)` builds
the proportional three-segment meter, bumping a non-empty bucket to one cell so
its colour still shows.

## API

| Symbol | Signature | Notes |
|---|---|---|
| `Build` | `func Build(ctx context.Context, opts Options) (*Site, error)` | Scans, renders, and indexes. The caller owns the returned `Site`'s search index. |
| `Site.Close` | `func (s *Site) Close() error` | Releases the search index; the `Site` is unusable afterwards. |
| `Site.Entries` | `func (s *Site) Entries() []*Entry` | Every entry in title order (a copy). |
| `Site.Entry` | `func (s *Site) Entry(slug string) *Entry` | The entry at a slug, or nil. |
| `Site.EntriesInSection` | `func (s *Site) EntriesInSection(name string) []*Entry` | Entries whose section name matches, in title order. |
| `Site.Sections`, `Site.Section` | `[]Section`, `(Section, bool)` | Configured sections. |
| `Site.Tags`, `Site.TagEntries` | `[]TagSummary`, `[]*Entry` | Tag cloud and one tag's entries. |
| `Site.Lexicon` | `func (s *Site) Lexicon() LexiconIndex` | Letter groups plus the parallel A–Z nav. |
| `Site.Graph`, `Site.GraphJSON` | `Graph`, `([]byte, error)` | Corpus graph and its encoded payload. |
| `Site.Redirects`, `Site.Redirect` | `[]Redirect`, `(Redirect, bool)` | Validated redirect mappings sorted by source route, and one lookup by route (normalized before matching). |
| `NormalizeRedirectPath` | `func NormalizeRedirectPath(p string) string` | Canonical route form for redirect sources and targets. |
| `Site.Search` | `func (s *Site) Search(ctx context.Context, query string, limit int) ([]Hit, error)` | Fulltext search with `ModeAny`; hits carry display data. |
| `Site.Stats`, `Site.Info` | `Stats`, `SiteInfo` | Corpus summary and branding. |
| `Site.API` | `func (s *Site) API() API` | Optional API docs configuration (`SpecURL`, local `Spec` bytes, `SpecName`). `API.Enabled()` reports whether the tab is on. |
| `Site.HookContext` | `func (s *Site) HookContext() hooks.SiteContext` | Site-scoped context for lifecycle actions. |
| `Options` | `Source`, `Sections`, `Info`, `AssetPrefix`, `Mark`, `Extensions`, `Search`, `Now`, `Hooks`, `Redirects`, `API` | Build configuration. |
| `Resolver` | `NewResolver`, `Add`, `Resolve` | Wikilink target → slug; also a `LinkResolver`. |
| `Callouts`, `Wikilinks`, `MDLinkRewrite` | `goldmark.Extender` | The site's markdown extenders. |
| `Slugify` | `func Slugify(s string) string` | Tag and anchor slug form. |

`Options.Mark` is a [[Views]] `Markdown` (the `content.Markdown` alias is the
same type); the site's wikilink and callout extenders are always added, and
`Extensions` appends caller extenders (such as the Lua `:::block` extension)
after them. The docs profile resolves `Options.Mark` from
`view.DefaultMarkdown()` plus the content tree's `[markdown]` overrides.
`Options.API` carries the optional API docs configuration (`site.API`) resolved
from `[api] spec`; the zero value disables the tab and artifact. `Options.Search` takes a `search.Opener`; nil uses the dependency-free memory
driver. `Options.Now`
overrides the clock used for freshness stats. `Options.Hooks` is the [[Site hooks]] registry; nil or empty keeps every invocation point on a
zero-allocation fast path. `Options.AssetPrefix` is the URL prefix the site's
assets are served or exported under; empty defaults to `/assets/`, and redirect
validation reserves that prefix plus its subtree. `Options.Redirects` adds
programmatic redirects alongside the per-entry `redirect_from` frontmatter and
`site.toml` `[[redirects]]`, under the same validation (see [Redirects for
moved pages](#redirects-for-moved-pages)).

A minimal build:

```go
package main

import (
	"context"
	"fmt"
	"os"

	"github.com/jordanbrauer/hex/site"
)

func main() {
	built, err := site.Build(context.Background(), site.Options{
		Source: os.DirFS("content"),
		Sections: []site.Section{
			{Name: "guides", Prefix: "/guides/", Title: "Guides"},
		},
		Info: site.SiteInfo{Title: "Docs"},
	})
	if err != nil {
		panic(err)
	}

	defer built.Close()

	entry := built.Entry("/guides/getting-started")
	fmt.Println(entry.Title, entry.Section.Title, entry.ReadMinutes)

	hits, err := built.Search(context.Background(), "install", 5)
	if err != nil {
		panic(err)
	}

	fmt.Println(len(hits), hits[0].Slug)
}
```

`site.Build` performs no I/O beyond the supplied `Source` and imports no web
framework. It is safe to build several sites in one process; each owns its own
index.

## Configuration

There are **two different `site.toml` files**, and they configure different
layers. Do not move keys between them.

### The content tree's `site.toml`

This is an optional file inside the content directory, read by the `hex gen docs`
command (`sitecfg.LoadSiteFile`). It describes a project on disk: identity,
sections, markdown pipeline, index budget, redirects, the optional API docs
tab, and the theme/assets layout, including the asset URL prefix.

```toml
title = "Docs"
description = "Public documentation."
github_url = "https://github.com/you/project"

theme = "../theme"
assets = "../public"
asset_prefix = "/assets/"

[[sections]]
name = "guides"
prefix = "/guides/"
title = "Guides"

[[redirects]]
from = "/old-guides"
to = "/guides/"

[api]
spec = "openapi.json"

[markdown]
gfm = true
footnotes = true
definition_list = false
typographer = true
linkify = true
highlight = true
unsafe = false

[search]
index_budget = 0
```

| Key | Default | Meaning |
|---|---|---|
| `title` | humanized content directory | Site title. |
| `description`, `github_url` | empty | Site metadata. |
| `theme` | `<dir>/theme`, then `<dir>/../theme` | Theme directory, relative to the content directory. |
| `assets` | `<dir>/../public`, then `<dir>/public` | Built frontend copied or served under the asset prefix (default `/assets/`). |
| `asset_prefix` | `/assets/` | URL prefix theme assets and the built frontend are served and exported under; redirect validation reserves the same route tree. It must be a clean non-root URL path. |
| `sections` | discovered first-level directories | Explicit section list; overrides discovery. |
| `redirects` | none | Explicit `[[redirects]]` declarations with `from` and `to` route paths; same validation as frontmatter `redirect_from` and programmatic redirects. |
| `api.spec` | none | Optional API docs tab. A local file path relative to the content tree (JSON or YAML) or an `http(s)` URL pointing at an OpenAPI document. Unset hides the tab, page, and artifact. |
| `markdown.*` | shared view defaults | `[markdown]` overrides resolved by the unified docs profile for both `hex gen docs` export and `--serve` preview. GFM, footnotes, typographer, linkify, and class-based highlighting default on; `unsafe` and definition lists default off. |
| `search.index_budget` | 256 KiB | Byte budget for `search-index.json`, applied by the shared profile to both served and exported builds. |

The `[api] spec` tab renders the OpenAPI document client-side through the
site-owned Scalar bundle (`assets/js/api.js`, built by the site frontend; no
CDN and nothing embedded in the hex binary). A local spec is copied beside the
page at `/api/openapi.json` (or `.yaml`); a remote `http(s)` URL is loaded
directly by the browser. A site's `api.html` template receives the rendered
`API` view model (`API.Enabled`, `API.SpecURL`) and the theme's header can show
the tab conditionally. When `[api]` is unset, the tab, page, and spec artifact
are absent. A local spec must be non-empty; unsupported schemes and missing
files fail the build. The spec normally comes from a model HTTP adapter's
generated OpenAPI 3.1 document (see [[Model HTTP and OpenAPI]]).

An explicit `--theme`, `--assets`, or `--title` flag beats this file; the asset
prefix comes from `asset_prefix` (there is no CLI flag for it yet). A relative
`theme` or `assets` path is resolved against the content directory, never the
process working directory. A project with no theme anywhere is an error; a
project with no built frontend is not. Both `hex gen docs` and
`hex gen docs --serve` resolve this file through the same docs profile, so
`[markdown]` and `[search]` overrides do not diverge between export and
preview.

### The `site` config namespace (provider)

`hex/site/provider` reads the `site` namespace from [[Configuration]] when it is
wired into a hex application. In an app's `config/site.toml` (or another source
file that becomes the `site` namespace) the keys are:

```toml
title = "Docs"
description = "Public documentation."
github_url = "https://github.com/you/project"

[[sections]]
name = "guides"
prefix = "/guides/"
title = "Guides"

[[redirects]]
from = "/old-guides"
to = "/guides/"

[api]
spec = "openapi.json"

[markdown]
gfm = true
footnotes = true
definition_list = false
typographer = true
linkify = true
highlight = true
unsafe = false

[search]
index_budget = 0
```

The provider's embedded defaults supply the same markdown pipeline and an
unset index budget; `api.spec` is resolved the same way as the content file
(local file relative to the content source or `http(s)` URL). This namespace
has **no** `theme` or `assets` keys: the
provider takes a `theme.Theme` as a Go field because a theme is a filesystem,
not a configuration value, and it resolves the app's built frontend from the
optional `"assets"` binding (or the explicit `Assets` field) instead. The
asset set's `Prefix()` is both the served asset route and the route tree
redirect validation reserves; there is no separate asset-prefix key here. The
content tree's `site.toml` layout keys stay CLI-only.

## Provider wiring

```go
package main

import (
	"io/fs"
	"os"

	"github.com/jordanbrauer/hex"
	configprovider "github.com/jordanbrauer/hex/config/provider"
	searchprovider "github.com/jordanbrauer/hex/search/provider"
	siteprovider "github.com/jordanbrauer/hex/site/provider"
	"github.com/jordanbrauer/hex/site/theme"
	webprovider "github.com/jordanbrauer/hex/web/provider"
)

func main() {
	th, err := theme.FromDirectory(os.DirFS("theme"))
	if err != nil {
		panic(err)
	}

	kernel := hex.New()

	// Register order is also boot order: config, search, site, web.
	err = kernel.Register(
		&configprovider.Provider{Sources: []fs.FS{
			siteprovider.Configs(),
			searchprovider.Configs(),
			webprovider.Configs(),
		}},
		&searchprovider.Provider{},
		&siteprovider.Provider{
			Source: os.DirFS("content"),
			Theme:  th,
		},
		&webprovider.Provider{}, // Assets set here are bound as "assets" and served by the site provider
	)
	if err != nil {
		panic(err)
	}

	// kernel.Bootstrap(ctx), serve, then kernel.Shutdown(ctx).
}
```

`hex/site/provider` binds:

| Binding | Value | Lifetime |
|---|---|---|
| `site` (configurable via `Binding`) | `*site.Site` | Per reload; a resolution before Bootstrap fails. |
| `site.renderer` | `*render.Renderer` | Per reload. |
| `site.hooks` | `*hooks.Registry` | Process lifetime; frozen at Boot. |
| `site.blocks` (soft) | `*lua.Blocks` | Resolved at Boot when `hex/site/lua/provider` registered. |

Its lifecycle is deliberate:

- **Register** reads config, resolves the optional `search` opener, creates the
  hook registry, and binds the site lazily. No site is built yet.
- **Boot** freezes the registry, adds the Lua block extension when present,
  resolves the asset set, builds the first snapshot, mounts the routes, installs
  the shared-boundary 5xx theme renderer, registers the site's MCP tools when
  `mcp` is bound, and runs `serve.started`.
- **Reload** rebuilds the site and renderer from the same source, swaps them
  atomically, closes the retired site's index, and runs `site.reloaded`. A
  failed reload keeps the previous snapshot serving.
- **Shutdown** closes the current site's search index.

`Provider.Profile`, when set, makes the provider resolve a fresh standalone
docs profile on Boot and every Reload instead of using the app's `Source`,
`Theme`, config namespace, and asset wiring. `hex/site/preview` uses it to boot
the same docs-profile construction path static export uses, while still mounting
the same routes, MCP tools, and error handling.

Register `hex/site/provider` **before** `hex/site/lua/provider`: the site
provider binds the hook registry in Register, the Lua provider loads scripts
into it, and Boot freezes it. Register `hex/web/provider` **after** the site
provider: Boot runs in registration order, and the web provider starts
accepting requests in its Boot, so it must come last. The site provider
resolves `http` and the optional `assets` binding during Boot, after every
Register has run, so the binding is visible whichever provider's Register
created it. When a `search.Opener` is bound as `search` by
`hex/search/provider`, the site indexes through it; otherwise it uses the memory
driver.

Assets resolve in this order: the explicit `Assets` field, then the `"assets"`
binding that `hex/web/provider` owns, then the theme's own static files alone.
A theme with no assets and no app set mounts no `/assets/` route; the provider
still serves pages. When a set exists, it mounts under its configured prefix
(`/assets/` by default), and redirect validation reserves that same prefix.
When a set exists, the theme's files are the fallback layer, so the project
frontend overrides a same-named theme file. That matches the static export's
copy order.

The `site` binding follows a reload, but a previously returned `*site.Site` is
retired once the requests holding it finish. Resolve per request (as the
provider's own handlers do) rather than caching it across reloads.

## Routes and outputs

A served site mounts these routes on the `hex/web` server:

| Route | Response |
|---|---|
| `GET /` | Landing page: sections and corpus stats. |
| `GET /tags` | Tag cloud. |
| `GET /tag/:slug` | One tag's pages. |
| `GET /lexicon` | A–Z index. |
| `GET /stats` | Stats page when the theme ships a `stats` template; otherwise the themed 404. |
| `GET /search` | Search page; an `HX-Request` gets the results fragment only. |
| `GET /search-index.json` | Browser search payload. |
| `GET /api` | API docs page when `[api] spec` is set and the theme ships an `api` template; otherwise the themed 404. |
| `GET /api/<spec-name>` | The configured local OpenAPI document (for example `/api/openapi.json`) when `[api] spec` is local. |
| `GET /api/graph` | Link graph, byte-identical to `graph.json`. |
| `GET <asset-prefix>*` | The resolved asset set under its configured prefix (default `/assets/*`): the project frontend, with theme assets underneath. |
| `GET /*` | Catch-all: an entry slug, then a section landing page (its prefix), then a declared redirect (301), then the themed 404. |

HTML responses carry `Cache-Control: no-cache`. Every handler reads the live
snapshot, so a reload changes what the URL serves without re-mounting routes.
When the theme ships a `500` template, the provider installs a `hex/web` error
renderer that renders it through the current snapshot for 5xx responses while
delegating normalization, reporting, and correlation to the shared HTTP error
boundary. Non-5xx errors, a theme without a `500` template, and template render
failures fall back to the boundary's RFC 9457 `application/problem+json`
response (see [[HTTP server]]). Raw Echo controllers mounted on the same server
share that boundary, so non-HTML routes get problem+json unless the theme's 500
renderer applies.

`hex gen docs` writes the same pages as files:

```text
out/
  index.html                     landing page
  404.html                       not found
  <slug>/index.html              one per entry
  <section-prefix>/index.html    one per section landing page
  <retired-route>/index.html     one per redirect_from or [[redirects]] source: meta-refresh + canonical, noindex
  tags/index.html                tag cloud
  tag/<tag-slug>/index.html      one per tag
  lexicon/index.html             A–Z index
  stats/index.html               only when the theme has a "stats" template
  search/index.html              self-contained client-side search page
  search-index.json              browser search payload
  api/index.html                 only when [api] spec is set and the theme has an "api" template
  api/<spec-name>                configured local OpenAPI document, e.g. api/openapi.json
  graph.json                     link graph (same payload as /api/graph)
  <asset-prefix>/…               theme assets, then the built frontend (project wins; default assets/)
```

The static export (`hex/site/export`) and the live preview (`hex/site/preview`,
behind `hex gen docs --serve`) both resolve the same unified docs profile
through `sitecfg.ResolveProfile`, then run the same `site.Build` +
`render.Renderer` path with its Markdown options, search budget, theme, assets
and prefix, hooks, and Lua blocks/scripts. Pages and configuration therefore
cannot drift between served and exported output, and hooks and blocks apply in
every build path, including `hex gen docs` and its preview.

Theme templates can also carry server-side `.lua`, `.tl`, and `.fnl` template
scripts beside them; `site/render` loads them from the theme's merged overlay
filesystem through `hex/view/lua` before parsing templates. Those are view
template scripts ([[Lua template scripts]]), distinct from the content-tree
`site` pipeline scripts and blocks in [[Site hooks]]. Both kinds load before
the build renders, apply to export and preview, and never execute in the
browser.

In an app kernel the hook registry comes from providers and freezes at Boot. A
standalone docs profile constructs a fresh registry and loads scripts from the
profile's script source, which defaults to the content source FS, so a `.lua`
script in the content tree applies to export and preview alike. Library callers
may supply explicit `Hooks`, `Blocks`, or `Scripts` through `gen.DocsOptions`,
`site/export.Options`, `site/preview.Options`, or `sitecfg.ProfileOptions`.
The browser search index is a separate artifact from the server-side index; it
is built by the renderer, budgeted, and capped per document (see [[Site rendering and themes]]).

## Failure modes

| Situation | Result |
|---|---|
| `Options.Source` is nil | `site: Options.Source is required` |
| Two files derive the same slug | scan error naming both paths |
| Unterminated, invalid, or non-mapping YAML frontmatter | strict parser error naming the source path |
| A filter returns the wrong type or an error | build fails, wrapped with the hook name |
| `entry.include` returns false | the page is dropped before rendering; any redirects it declared are dropped with it |
| A redirect source is empty, the root, reserved, extension-bearing, an entry/section route, or declared twice | build error naming the declaring file or redirect declaration |
| A redirect source is its own target | build error |
| A redirect target names no published entry or section | build error naming the declaring file or redirect declaration |
| A wikilink target matches nothing | muted span, recorded in `Missing`; build continues |
| `search.document` changes the document ID | build error |
| `site.entries` names an unknown or duplicate slug | build error |
| A theme is missing a page template | render error for that page; `HasPage` reports it |
| `hex gen docs` output is `"."`, `".."`, `"/"`, or empty | refused before writing |
| `[api] spec` is missing, empty, or an unsupported scheme | build error naming the spec; the API tab and artifact are not written |
| Resolve `site` before Bootstrap | the provider's "the site is not built yet" error; resolving it without the provider registered is `container: binding "site" not found` |
| A reload fails | previous snapshot keeps serving; the error is returned to the watcher |
| A Lua script fails to load | profile resolution fails naming the script path |

## Threading and ownership

- A `Site` is immutable after `Build` and safe to read concurrently. Query
  methods return copies of their slices; `Entry` values themselves are shared.
- The `Site` owns its search index. `Close` releases it and makes the site
  unusable; the provider closes the retired index after in-flight requests
  release the old snapshot.
- Renderers are immutable after construction, which is what lets a reload swap a
  whole snapshot without locking request paths.
- Hooks run in the build's single goroutine. A hook must not retain or mutate a
  context value; return a replacement instead.
- `Resolver` is mutable between scan and render and read-only during a render
  pass. Build it once per corpus, not per page.

## References

- GoDoc: [`hex/site`](https://pkg.go.dev/github.com/jordanbrauer/hex/site),
  [`hex/site/provider`](https://pkg.go.dev/github.com/jordanbrauer/hex/site/provider),
  [`hex/site/preview`](https://pkg.go.dev/github.com/jordanbrauer/hex/site/preview)
- ADR-0022 (`docs/adr/0022-wiki-engine-in-framework.md`) — the docs engine lives
  in the framework; decision-13 renamed the CLI group `hex site`, which was
  later retired in favour of `hex gen docs`.
- ADR-0023 (`docs/adr/0023-frontend-is-generator-scaffolding.md`) — the engine
  embeds no theme, CSS, or JavaScript.
- ADR-0028 (`docs/adr/0028-unified-view-docs-pipeline.md`) — view owns the page,
  Markdown, frontmatter, and template-bundle pipeline; site is a docs profile
  over it, with export/preview parity.
- ADR-0019 (`docs/adr/0019-hex-content.md`, superseded by ADR-0028) — content
  loading facade; ADR-0020 (`docs/adr/0020-hex-search.md`) — indexing.
- Tests: `site/build_test.go`, `site/graph_test.go`, `site/wikilinks_test.go`,
  `site/provider/provider_test.go`, `site/export/export_test.go`,
  `site/export/profile_test.go`, `site/preview/preview_test.go`,
  `site/preview/profile_test.go`, `site/sitecfg/profile_test.go`
- Related: [[Views]], [[Content]], [[Search]], [[Site rendering and themes]],
  [[Site hooks]], [[MCP]], [[Configuration]], [[Providers]]
