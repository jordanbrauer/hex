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

Hooks run at **build and reload time only** — never per request. `hex gen
docs --serve` builds once and rebuilds on watcher reloads; `hex gen docs`
renders through the same `site.Build` path, so pages cannot drift. The static
export carries no registry, though: hooks are registered in an app kernel, so
they apply to in-process builds (serve, or an app calling `site.Build` with
`Options.Hooks`) and not to the CLI's `hex gen docs` artifact. The engine is
described in ADR-0022 (`docs/adr/0022-wiki-engine-in-framework.md`) and its data
model in [[Site engine]]; hooks are its build-time extension seam. [[Build and
style a docs site]] shows the build they hook into and why the CLI's static
export carries no
registry.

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

`site.block` (the `:::name` shortcode) needs no registry and keeps working on its
own. `site.filter` and `site.action` return `(true, nil)` on success and
`(nil, message)` for an unknown name, a wrong kind, a non-integer priority, a
missing `site.hooks` binding, or a registry that is already frozen.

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

Within one build: `build.before`; per page `entry.frontmatter` then
`entry.include`; `markdown.source`, the HTML / TOC / plaintext filters,
`entry.finalized`, `page.rendered`; then `site.entries`, `search.document`, and
finally `build.after`. The scan phase (`entry.frontmatter` / `entry.include`) runs
for every page before any body renders — wikilinks need the whole corpus first —
so it is not interleaved with the render hooks.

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

`SiteContext` carries site-wide data, with one summary per published page:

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
  partial or half-filtered site is published.
- **Actions are tolerant.** A failing action is logged and the remaining actions
  still run; it cannot fail the build.
- **HTML, TOC and plaintext are independent.** The outline and plaintext derive
  from the parsed AST, so `markdown.html` filters never silently change them. A
  script that changes document structure must adjust `page.toc` and
  `page.plaintext` too — re-extracting them from filtered HTML is lossy and
  expensive.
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
