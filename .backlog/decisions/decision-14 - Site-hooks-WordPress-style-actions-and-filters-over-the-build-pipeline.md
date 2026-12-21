---
id: decision-14
title: 'Site hooks: WordPress-style actions and filters over the build pipeline'
date: '2026-12-05T00:00:00Z'
status: accepted
---
## Context

The site feature's Lua layer is a single extension point: `:::name` block
handlers (shortcodes) registered from Lua and rendered at build time
(TASK-47). That is not a plugin surface — it cannot revise content,
filter pages, adjust indexing, or react to lifecycle events.

The obsolete engine plan had sketched "blocks and filters"; only blocks
landed. Meanwhile the framework already has every seam a hook system
needs: the two-phase `content` loader, per-page rendering, entry/site
finalisation, `hex/search` indexing, `site/render` view models, the
provider lifecycle, and the `hex/lua` runtime with its Teal/manpage
documentation pipeline.

Owner direction: go all the way — a WordPress-shaped action/filter
registry layered on top of the existing shortcodes.

## Decision

Site hooks are **actions and filters** over the build pipeline, registered
from Go or Lua into **one registry**, with dot-namespaced names, integer
priorities (default 10), stable tie-break by registration order, and the
registry frozen after Boot.

- **Filters** receive a value plus context and return a replacement
  (`apply_filters`); **actions** receive context and return nothing
  (`do_action`).
- The engine's own built-ins and consumer/app code use the same
  mechanism through a new typed Go package `site/hooks`; Lua reaches it
  through `site/lua` (`require("site")`).

```lua
local site = require("site")

site.filter("markdown.html", function(html, page)
  return html:gsub("TODO", '<span class="todo">TODO</span>')
end, 20)

site.filter("entry.include", function(include, page)
  return include and page.meta.draft ~= true
end)

site.action("build.after", function(ctx) print("built " .. #ctx.entries) end)
```

### Hook catalogue (v1)

| Phase | Hook | Kind | Value / purpose |
|---|---|---|---|
| Scan | `entry.include` | filter | bool — drop pages (drafts/private) before render |
| Frontmatter | `entry.frontmatter` | filter | table — mutate decoded meta before entries exist |
| Render | `markdown.source` | filter | string — body before goldmark |
| Render | `markdown.html` | filter | string — rendered HTML (after shortcodes) |
| Render | `page.toc` / `page.plaintext` | filter | table/string — after extraction |
| Finalize | `entry.finalized` | filter | page table — title/summary/flags before indexes |
| Site | `site.entries` | filter | ordered list — reorder/suppress before stats/lexicon/search |
| Index | `search.document` | filter | doc table — shape docs handed to hex/search |
| Lifecycle | `build.before` / `build.after` | action | site context |
| Lifecycle | `page.rendered` | action | per-page side effects |
| Serve | `serve.started` / `site.reloaded` | action | serve lifecycle incl. the watcher swap (TASK-56) |

Not v1: request-time HTTP middleware hooks, template-function
registration from Lua, theme template overrides (the overlays mechanism
owns that).

### Context objects

Explicit documented tables (no reflection over Go structs); Go filters get
typed `PageContext` / `SiteContext` equivalents:

```lua
page = {
  slug, title, summary, source_path,
  section = { name, prefix, title },
  meta = { tags = {...}, aliases = {...}, owner, verified_until,
           infobox = {...}, extra = {...} },
  flags = { draft = false },
  html, plaintext, toc = {...}   -- only where the hook owns them
}
```

Read-only by convention except where a filter returns a replacement.

### Semantics

- **HTML vs TOC/plaintext are independent.** TOC and plaintext derive
  from the AST, so `markdown.html` filters do not alter them; a script
  that changes structure must adjust `page.toc` / `page.plaintext` too.
  (Re-extracting them from filtered HTML is lossy and expensive — rejected.)
- **Failure policy.** Content-changing filters fail the build (strict);
  actions log and continue (tolerant). Never silently corrupt output.
- **Hooks run at build/reload time**, not per request. Serve builds once
  (and on watch reload); `site.reloaded` reports the swap.

### Plumbing

- `site/hooks`: registry with typed Go helpers, priority ordering,
  contexts, invocation with error translation.
- `site.Build` invokes hooks at the catalogue's points; `site/provider`
  binds the registry as `site.hooks` so app providers can add Go filters
  before Boot; `site/lua` bridges `site.filter` / `site.action` with
  priority and table↔context conversion, loading scripts from the same
  `Source` FS as blocks.
- The registry freezes at Boot; reload rebuilds the site through it.
- **Docs contract**: hook names and context shapes are public API — Teal
  stubs (`lua/teal`, which generate `docs/man/hex.3.md`) and a page under
  `docs/wiki/content` must document them.

## Open items — settled 2026-12-06

1. **Catalogue stays as recorded.** No `site.config` or `link.rewrite`
   hooks, and no bespoke boost field on `search.document` (weighted fields
   already bias ranking). Feeds and sitemaps are *build outputs*, not
   hooks — tracked as TASK-89 (engine-owned `sitemap.xml` / `feed.xml`).
2. **No hooks-specific file-writing API.** Hook scripts write files with
   whatever bindings the environment already exposes — `os`/`io` and the
   existing `hex/disk` Lua bindings are the disk/fs surface, not a new
   `ctx.emit`. Sandbox scoping is a `hex/lua` concern (TASK-86), not
   something hooks invent in parallel.
3. **Request-time hooks are out of v1**, tracked as TASK-90: hooks run at
   build/reload time only; serve builds once and on watcher reloads. The
   per-request seam is a post-1.0 design (caching and render-cost
   implications need their own thought).
4. **Trusted-repo-local posture only** — hooks inherit decision-6's
   threat model (the same script files are already plugin code). A
   restricted environment is TASK-86; until it exists, hooks run with the
   plugin runtime's environment and its preloaded modules.

## Consequences

- Filters/actions become the supported extension seam; shortcodes remain
  as the in-markdown convenience layered on top.
- `site.Build` grows invocation points; they must stay cheap when no
  hooks are registered (empty-registry fast path).
- Testing story: black-box per-hook tests (Go filter registered in a
  fixture; Lua script per hook in `site/lua/testdata`), determinism
  tests for priorities/tie-break, failure-policy tests, and a golden
  docs-site build exercising one filter and one action.
- Implementation landed as TASK-111 (Go registry) and TASK-112 (Lua bridge),
  both Done; feeds/sitemap (TASK-89) and request-time hooks (TASK-90) remain
  open follow-ups.
