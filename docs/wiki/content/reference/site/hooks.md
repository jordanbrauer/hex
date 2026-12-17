---
title: Site hooks
summary: "The site build pipeline's filters and actions: the hook catalogue, Go and Lua registration, contexts, and failure semantics."
aliases: [filters, actions, site filters, site actions]
tags: [reference, site]
verified_until: 2027-06-08
infobox:
  package: "`hex/site/hooks`"
  binding: "`site.hooks`"
  related: "[[Site engine]], [[Site rendering and themes]], [[Lua bindings]]"
---

# Site hooks

The site engine exposes its build pipeline through one registry of **filters** and
**actions**. A filter transforms a value and returns its replacement; an action
observes a lifecycle point and returns nothing. Hooks come from Go or Lua, and both
sides drive the same registry.

Hooks run at **build and reload time only** — never per request. Every build
path applies them: an app kernel builds with the registry providers assembled
and freezes it at Boot; `hex gen docs` and `hex gen docs --serve` resolve the
same unified docs profile (`sitecfg.ResolveProfile`) with a fresh registry and
load Lua scripts from the profile's script source (defaulting to the content
source FS), so export and preview cannot drift. Library callers may supply an
explicit registry, block set, or script FS through `gen.DocsOptions`,
`site/export.Options`, `site/preview.Options`, or `sitecfg.ProfileOptions`.
There is no export-only or serve-only hook stage.

The engine is described in ADR-0022
(`docs/adr/0022-wiki-engine-in-framework.md`), its data model in [[Site engine]], and the view page stages the catalogue maps onto in ADR-0028
(`docs/adr/0028-unified-view-docs-pipeline.md`). [[Build and style a docs site]] shows the build they hook into.

> [!NOTE]
> Site hooks and blocks are build-pipeline scripts loaded from the profile's
> script source. They are not template scripts: helpers and data defaults
> colocated with theme templates are a separate view feature described in
> [[Lua template scripts]].

## Registering a Go hook

Register from an app provider's `Register`, after `site/provider` (which binds the
registry) and before `Boot` (which freezes it):

```go
reg, err := container.Make[*hooks.Registry](app, "site.hooks")
if err != nil {
	return err
}

return hooks.AddFilter(reg, hooks.MarkdownHTML, hooks.DefaultPriority,
	func(html string, page hooks.PageContext) (string, error) {
		return strings.ReplaceAll(html, "TODO", `<span class="todo">TODO</span>`), nil
	})
```

Filters and actions run in **priority order** (lowest first; the default is
`hooks.DefaultPriority`, 10), and equal priorities keep **registration order**.
After Boot the registry is frozen: a later registration returns `hooks.ErrFrozen`,
so a build only ever sees the hooks serving started with.

Hook names outside the catalogue are rejected at registration
(`hooks.ErrUnknownHook`), as is registering a filter as an action or the reverse
(`hooks.ErrWrongKind`). Typed registration (`hooks.AddFilter`, `hooks.AddAction`)
also checks the value and context types up front, so a mismatched callback fails
when it registers rather than when the first page renders.

## Registering a Lua hook

Lua reaches the same registry through the `site` module, installed by
`hex/site/lua/provider` from the app's script tree. Register `site/provider`
**before** `hex/site/lua/provider`: the site provider binds `site.hooks` in
Register, the Lua provider loads scripts (between Register and Boot), and Boot
freezes the registry and builds. That ordering is what makes a script's filter
part of the very first build.

```lua
local site = require("site")

local ok, err = site.filter("markdown.html", function(html, page)
  return (html:gsub("TODO", '<span class="todo">TODO</span>'))
end, 20)
if not ok then
  error(err)
end

ok, err = site.action("build.after", function(ctx)
  print("built " .. #ctx.entries .. " pages")
end)
```

`site.block` (the `:::name` shortcode) needs no hook registry: it attaches to
the shared Markdown builder and runs in every build path, including `hex gen
docs` export and preview. In an app kernel, register `site/provider` before
`hex/site/lua/provider` so the Lua provider loads scripts into the bound
registry between Register and Boot. In a standalone docs profile,
`sitecfg.ResolveProfile` installs the module into a fresh environment and
loads scripts from the profile's script FS (defaulting to the content source
FS) before the build; explicit `Hooks`, `Blocks`, and `Scripts` options may
replace or extend that wiring in code.

`site.filter` and `site.action` return `(true, nil)` on success and
`(nil, errTable)` — a structured Lua error table whose rendered message or
`err.message` names the problem — for an unknown name, a wrong kind, a
non-integer priority, a missing `site.hooks` binding, or a registry that is
already frozen.

Context tables are explicit, not reflected from Go structs: a `page` table
(`slug`, `title`, `summary`, `source_path`, `section`, `meta`, `flags`, and
`html`/`plaintext`/`toc` only for the hook that owns them) and a `site_context`
table (`info`, `entries`). They are read-only by convention: a filter changes the
corpus by returning a replacement value. The `frontmatter` and `page_meta`
records expose `redirect_from` as a string list: leaving it out preserves the
authored redirects, a returned list replaces them, `{}` clears them, and every
replacement goes through the same redirect validation as frontmatter. The
generated `site.d.tl` stub declares the records, so `hex(3)` documents them under
**TYPES** next to the module's functions; the stub and the module docs
(`site/lua/docs/`) are the reference for the exact fields.

Teal callers type the callback the way the stub declares it —
`function(value: any, context: any): any` for a filter, `function(context: any)`
for an action, and `function(ctx: any): string` for a block — and reach context
fields through the documented record shapes.

## Catalogue

| Phase | Hook | Kind | Value → context |
|---|---|---|---|
| Scan | `entry.include` | filter | `bool` → `PageContext` — publish or drop the page |
| Frontmatter | `entry.frontmatter` | filter | `Frontmatter` → `PageContext` — replace decoded meta before entries exist |
| Render | `markdown.source` | filter | `string` → `PageContext` — body before goldmark parses it |
| Render | `markdown.html` | filter | `string` → `PageContext` — rendered HTML, after shortcodes |
| Render | `page.toc` | filter | `[]TOCItem` → `PageContext` — extracted outline |
| Render | `page.plaintext` | filter | `string` → `PageContext` — extracted plaintext |
| Finalize | `entry.finalized` | filter | `Page` → `PageContext` — title, summary, meta, flags before indexes |
| Site | `site.entries` | filter | `[]string` → `SiteContext` — published slug order (reorder or suppress) |
| Index | `search.document` | filter | `Document` → `SiteContext` — one document handed to `hex/search` |
| Lifecycle | `build.before` | action | `SiteContext` — before the scan |
| Lifecycle | `build.after` | action | `SiteContext` — once the site is assembled |
| Lifecycle | `page.rendered` | action | `PageContext` — per-page side effects, finished page included |
| Serve | `serve.started` | action | `SiteContext` — once routes are mounted |
| Serve | `site.reloaded` | action | `SiteContext` — after a rebuild swapped the snapshot |

## Invocation order

The unified stage order maps the catalogue onto view's page pipeline:

1. `build.before` action, before scanning.
2. Page scan/load: strict frontmatter parse, slug derivation, duplicate-slug
   rejection.
3. `entry.frontmatter` filter, then `entry.include` filter (a frontmatter
   replacement feeds the include flags), then resolver seeding from the kept
   pages' titles, slugs, and aliases.
4. Per page: `markdown.source` filter (view's `BodyTransform`), the shared
   goldmark render with the docs extensions (wikilinks, callouts, relative-link
   rewrite) and the Lua `:::block` extension, then `markdown.html`, `page.toc`,
   and `page.plaintext` filters over the independent artifacts derived from one
   AST, then `entry.finalized`, then the `page.rendered` action.
5. `site.entries` filter, redirect validation, backlink inversion, tags,
   lexicon, stats, `search.document` during index build, then `build.after`.
6. Serve lifecycle: `serve.started`, then `site.reloaded` after a reload swaps
   the snapshot.

The scan phase runs for every page before any body renders — wikilinks need the
whole corpus first — so it is not interleaved with the render hooks. `hex/view`
owns the generic page-stage seams (`BodyTransform`, the HTML/TOC/plaintext
transforms, `Finalize`, `Rendered`); `hex/site/hooks` maps its catalogue onto
them and `hex/site/lua` blocks attach to the shared Markdown builder. There is
no second hook or block mechanism in view.

Within one hook, filters thread their replacement value; the context is the same
read-only value for every filter in the chain.

## Contexts

Hooks never see engine internals — contexts are explicit, documented values
(`hex/site/hooks`). Both are passed by value and are read-only: a filter changes
the corpus by **returning** a replacement, not by mutating its context.

`PageContext` carries the page's identity and, only for the hook that owns that
artifact, the rendered output:

```text
PageContext
  Page
    Slug, Title, Summary, SourcePath string
    Section  Section   { Name, Prefix, Title }
    Meta     Frontmatter { Title, Summary, Aliases, RedirectFrom, Tags,
                           Owner, VerifiedUntil, Infobox, Extra }
    Flags    Flags     { Draft }
  HTML       string      // markdown.html, page.rendered
  PlainText  string      // page.plaintext, page.rendered
  TOC        []TOCItem   // page.toc, page.rendered
```

`SiteContext` carries site-wide data, with one summary per published page once
entries exist (empty at `build.before`):

```text
SiteContext
  Info     SiteInfo { Title, Description, GitHubURL }
  Sections []Section
  Entries  []EntrySummary { Slug, Title, Summary }
```

`site.entries` receives and returns slug strings. A returned slug must name a
scanned page: unknown or duplicate slugs fail the build, so an ordering hook can
drop a page but cannot invent one. `entry.finalized` applies only the returned
title, summary, meta and flags — section and source path are scan-owned — and
cannot change a page's slug (the page's URL and the corpus' link key).
`search.document` cannot change a document's ID, which is the slug search results
map back to.

## Semantics

- **Filters are strict.** A filter error fails the build, wrapped with the hook
  name; a filter that returns the wrong value type is reported the same way. No
  partial or half-filtered site is published. Lua filter callbacks run through a
  protected call plus a last-resort recover; raw Lua errors, runtime errors, Go
  binding panics, and structured Lua error tables all surface as canonical
  failures preserving code/kind/attrs; raised/runtime/panic failures carry a
  local traceback (a returned error table carries its metadata without one).
- **Actions are tolerant.** A failing action is logged with its traceback and
  the remaining actions still run; it cannot fail the build.
- **Blocks fail the build.** A `:::name` Lua block callback panic or error
  fails rendering with a canonical error and local traceback.
- **Synchronous and trusted.** Lua hooks load and run synchronously at
  build/reload time, never per request; asynchronous event/actor handlers must
  not call the hook environment directly without an owner loop. Lua is trusted
  per decision-6, and recover cannot catch infinite loops, OOM, or fatal runtime
  errors.
- **HTML, TOC and plaintext are independent.** The outline and plaintext derive
  from the parsed AST, so `markdown.html` filters never silently change them. A
  script that changes document structure must adjust `page.toc` and
  `page.plaintext` too — re-extracting them from filtered HTML is lossy and
  expensive.
- **One seam, no second mechanism.** Page stages belong to `hex/view`; the
  hook catalogue and Lua blocks map onto them, so served, previewed, and
  exported builds run the same hooks.
- **Empty registries are free.** With no hook registered, every invocation point
  short-circuits before building a value or context.
- **Wikilinks resolve before finalization.** The resolver is seeded from the
  scanned frontmatter, so an `entry.finalized` title change does not retarget
  `[[wikilinks]]` that already resolved; use `entry.frontmatter` to change the
  titles links resolve against.

## Not in v1

Request-time HTTP hooks (the build/reload seam only), arbitrary hook names outside
the catalogue, and a hooks-specific file-writing API — hook code writes files with
the environment's existing disk and `fs.FS` surface. Hooks are trusted, repo-local
plugin code: the same threat model as `:::name` block handlers.
