---
id: doc-5
title: Zine Engine Plan
type: specification
created_date: '2026-12-04T22:46:00Z'
---

# Docs/Wiki Engine — Plan (P0)

> Drafted in the `wiki` repo; Track-1 (hex) portions accepted and moved —
> the ADRs now live in `hex/docs/adr/` (0018–0021) and Track-1 work
> landed in milestone m-2 ("zine P0 upstream").
>
> **Superseded, and now landed (2026-12-05):** Track 2 was ported into the
> framework as `hex/wiki` (ADR-0022, decision-7, milestone m-3 complete) —
> `hex wiki serve`/`build` ship, and hex's own docs are the dogfood site. The three-track/
> three-layer framing below is fully historical context: Track 3 is also
> retired (decision-8) — `hex wiki serve`/`build` is the consumer, and
> app-mode sites are just hex apps. No plan material remains that hex does
> not own.

## Why

The current `wiki` binary started as a prototype, but its **service layer** —
the content model, wikilink resolver, backlink graph, tag/lexicon indexes, and
MCP surface — is genuinely good. We want to extract that into a reusable
**docs/wiki engine** whose frontend/theme is swappable, built on the `hex`
framework.

The prototype fused four concerns into one package tree: content model,
app-specific live data, rendering, and HTTP/MCP. Untangling that fusion is
the work. The principle:

> **hex = mechanism any content app needs. Engine = docs opinion.**
>
> If it needs to know what a "wikilink," "section," "tag," or "freshness date"
> is → engine. If it is "walk a tree of markdown, parse frontmatter, render,
> serve, search, transport tools" → hex.

## Three tracks

```
TRACK 1  hex (framework primitives)          ← upstream, generic
         content  (fs.FS → frontmatter+markdown → Page)
         mcp      (MCP transport + provider, wraps mcp-go)
         search   (fulltext abstraction + drivers)  [ADR-0020 / TASK-18]
         web      (embed.FS static, correct compression)
         view     (layout helpers, extensible goldmark)   [small]

                                   ▲  consumed by
TRACK 2  engine module (docs opinion)        ← the reusable "service"
         Site, Frontmatter, wikilinks, backlinks, sections,
         tags, lexicon, infobox, freshness, Theme, Enricher,
         + hex providers (the installable "plugin")

                                   ▲  consumed by
TRACK 3  consumer app (the wiki)             ← thin; app-specific only
         app-specific Enrichers, brand Theme, deploy
```

**Deferred (not P0):** standalone `cmd/` binary (Hugo-style `init/new/serve/
build`), static-site export, theme-system polish beyond a default theme, FTS
ranking tuning, PDF export.

## Decisions

Settled and unresolved items are tracked in [`DECISIONS.md`](doc-6%20-%20Zine-Engine-Decisions.md).
Locked decisions below; open ones live there.

| # | Decision | Rationale |
|---|----------|-----------|
| P0-1 | Three tracks as above; binary/static-export deferred | Keep P0 to lib + primitives + providers |
| P0-2 | **Frontmatter parsing lives in new `hex/content`, not `view/md`** | `Preprocessor` returns only a string; structurally cannot carry metadata |
| P0-3 | **Parsed frontmatter = the page's render input data** (analogue of a decoded request body → template) | Content = decode/parse/render; view = render. Clean seam |
| P0-4 | **Indexing/search lives in `hex/search`; engine leans on it** (dogfood, no bespoke searcher) | One search primitive; engine stays thin |
| P0-5 | **`view/md` and `hex/content` stay separate packages** | markdown *templates* vs markdown *content files* are different concerns |
| P0-6 | **`hex/mcp` goes upstream** (mirrors `hex/ai`) | MCP is transport, like `hex/web` wraps echo; consumers define tools |
| P0-7 | Engine keeps the docs opinions (see Track 2) | These are the product |
| P0-8 | Engine is a **3-layer split**: hex-free `zine` core → `provider/` hex adapter → consumer app; core ships framework-free defaults (Source, markdown, NaiveSearcher, renderer, stdlib `http.Handler`), `provider/` swaps in hex | Reusable outside hex; usable under hex, plain net/http, and a future CLI |
| P0-9 | Engine module = `github.com/jordanbrauer/zine`; config namespace `zine.*` | Consistent module + config naming |

## Upstream components (Track 1)

| Component | Package | ADR / tracker | Engine drops |
|-----------|---------|---------------|--------------|
| Content loading + frontmatter | **`hex/content`** | [ADR-0019](../../../docs/adr/0019-hex-content.md) | loader, scan, frontmatter parse, markdown render, PlainText, TOC |
| MCP transport + provider | **`hex/mcp`** | [ADR-0021](../../../docs/adr/0021-hex-mcp.md) | transport wiring, tool/resource plumbing |
| Static assets + compression | **`hex/web`** | [ADR-0018](../../../docs/adr/0018-hex-web-static-and-compression.md) | static handler, compression middleware |
| Fulltext search | **`hex/search`** | [ADR-0020](../../../docs/adr/0020-hex-search.md) (TASK-18) | `NaiveSearcher` entirely |
| Layout helpers + extensible goldmark | `hex/view` | tracked delta (below) | template plumbing |

### Smaller deltas (in the master plan, not full ADRs)

- **`hex/view` layout helpers** — `{{block}}`-style composition / slots so
  page templates don't hand-roll layout wiring. Low priority; engine's own
  `Theme` can compensate until it lands.
- **`hex/view/md` extensible goldmark** — let callers register extra goldmark
  extensions on the md preprocessor (kept separate from `content`). Options
  exist today via `viewmd.New(goldmark.Markdown)`; this just surfaces it.

## Engine module (Track 2)

See `engine.md` (wiki repo). Summary: a downstream Go module that consumes
`hex/content`, `hex/search`, `hex/mcp`, `hex/web`, `hex/view` and adds the docs
opinions plus a `provider` subpackage that any hex app installs.

### Implementation specs

Code-level companions (illustrative source, not final):

- [`content-loader.md`](doc-8%20-%20hex-content-Loader-Spec.md) — `hex/content` frontmatter split,
  goldmark pipeline, two-phase `Scan`/`Render`, TOC + plaintext AST walk, the
  engine-side `[[wikilink]]` extender wiring.
- `provider-boot.md` (wiki repo) — the engine `Provider`/`Providers`
  composite, `content → web → mcp` sub-providers, `Boot` (load → index → Site →
  mount), config, and the thin consumer wiring.
- `theme.md` (wiki repo) — the Theme contract: interface, on-disk layout,
  template composition, view models, funcs, design tokens, asset hashing,
  overlay/fallback, and the `/search-index.json` shape.

Open and locked decisions: [`DECISIONS.md`](doc-6%20-%20Zine-Engine-Decisions.md).

## Sequencing

Dependency order; each hex item lands independently in `hex`.

1. **`hex/web`** static assets + compression correctness — small, independent.
2. **`hex/view`** layout helpers + extensible goldmark — small, optional.
3. **`hex/content`** — the bold one; needs goldmark config settled.
4. **`hex/search`** — interface contract + `memory`/`sqlite` drivers ([ADR-0020](../../../docs/adr/0020-hex-search.md)).
5. **`hex/mcp`** — wraps `mcp-go`, mounts on `hex/web`.
6. **Engine module** — wires 1–5 into `Site`/`Theme`/providers.
7. **Consumer wiki rebuild** — thin consumer proving the boundary holds.

## Definition of done (P0)

- hex ships `content`, `mcp`, `search` (iface + FTS), `web` static/compression,
  and `view` helpers — each with provider subpackage, embedded config, tests.
- Engine module ships `Site`, `Frontmatter`, wikilink resolver, backlink graph,
  tag/lexicon indexes, `Theme`, `Enricher`, and a `provider` bundle + granular
  providers + stdlib `http.Handler` (site + `/search-index.json` + `/mcp`).
- The consumer wiki runs as a thin consumer: engine providers + app
  Enrichers + brand Theme, no engine code copied.

## Open questions

None — all P0 decisions are resolved. See [`DECISIONS.md`](doc-6%20-%20Zine-Engine-Decisions.md) for
the decision log (OPEN-1…OPEN-9 resolved there).
