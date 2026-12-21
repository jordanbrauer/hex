---
id: doc-6
title: Zine Engine Decisions
type: other
created_date: '2026-12-04T22:46:00Z'
---

# Decisions — log

> **Superseded (2026-12-05):** the engine no longer lives in a separate
> module. `hex/wiki` now ports the zine core into the framework
> (ADR-0022, backlog decision-7); P0-8 and P0-9 below are historical.
> Live work: milestone m-3 "hex/wiki engine". Track 3 is retired
> (decision-8): the CLI is the consumer. Frontend ownership is settled by
> decision-11 / ADR-0023 (generator scaffolding; hex embeds nothing).
>
> All P0 decisions are resolved. **Locked** items are recorded in an ADR/plan
> doc; **Resolved** items were open questions now settled. **Deferred** = out of
> P0, tracked for later.
>
> Scope note: hex-track decisions (P0-2…6, OPEN-2, OPEN-4) are encoded in
> `docs/adr/0018–0021`. Engine-track entries (P0-7…9, OPEN-1,3,5–9) are
> informational here — their full specs live in `wiki/plan/` until the
> `zine` module repo exists.

---

## Locked

| # | Decision | Where |
|---|----------|-------|
| P0-1 | Three tracks (hex primitives / engine module / consumer app); binary + static export deferred | [README](doc-5%20-%20Zine-Engine-Plan.md) |
| P0-2 | Frontmatter parsing lives in `hex/content`, not `view/md` | [ADR-0019](../../../docs/adr/0019-hex-content.md) |
| P0-3 | Parsed frontmatter = page render input (analogue of a decoded request body) | [ADR-0019](../../../docs/adr/0019-hex-content.md) |
| P0-4 | Indexing/search in `hex/search`; engine dogfoods it, no bespoke searcher | [ADR-0020](../../../docs/adr/0020-hex-search.md) |
| P0-5 | `view/md` and `hex/content` stay separate packages | [ADR-0019](../../../docs/adr/0019-hex-content.md) |
| P0-6 | `hex/mcp` upstream (transport + provider, mirrors `hex/web`) | [ADR-0021](../../../docs/adr/0021-hex-mcp.md) |
| P0-7 | Engine keeps docs opinions (wikilinks, backlinks, sections, tags, lexicon, infobox, freshness, Site, Theme, Enricher) | engine.md (wiki repo) |
| P0-8 | ~~Engine is a **3-layer split**: hex-free `zine` core (own Source/markdown/NaiveSearcher/renderer/stdlib handler) + `provider/` hex adapter + consumer app; only `provider/` imports hex~~ **SUPERSEDED by ADR-0022 / decision-7** — ported into the framework as `hex/wiki` | engine.md (wiki repo) |
| P0-9 | ~~Engine module = `github.com/jordanbrauer/zine`; config namespace `zine.*`, bindings `zine.*`~~ **SUPERSEDED by ADR-0022 / decision-7** — package is `hex/wiki`; `zine` repo archived | engine.md (wiki repo) |

**Resolved during design (don't reopen):**

- `hex/content` is **two-phase** (`Scan` → caller builds resolver → `Render`; `Load` = convenience) — cross-file `[[wikilinks]]` need the full frontmatter index before bodies render. [ADR-0019](../../../docs/adr/0019-hex-content.md), [content-loader.md](doc-8%20-%20hex-content-Loader-Spec.md)
- Default search driver = **`sqlite`** (FTS5 via `modernc.org/sqlite`); `memory` for tests/small corpora. [ADR-0020](../../../docs/adr/0020-hex-search.md)
- `/mcp` route is **mounted by `hex/mcp`'s provider**; the engine only registers tools. [ADR-0021](../../../docs/adr/0021-hex-mcp.md), provider-boot.md (wiki repo)
- The engine owns **stdlib `html/template`** for themes (not `hex/view`). theme.md (wiki repo)
- Exact-title search boost is an **engine-side top-K re-rank**, never a `search` special case. engine.md (wiki repo)

---

## Resolved (formerly open)

| # | Question | Decision |
|---|----------|----------|
| OPEN-1 | Engine name / module path | **`github.com/jordanbrauer/zine`**; config namespace `zine.*`, container bindings `zine.*`, config files `zine.toml`/`zine.cue`. |
| OPEN-2 | `hex/content` section granularity | **`content` has no section concept.** `Loader.Dirs` replaced by a generic `Include func(path string) bool` path predicate; the engine groups pages into `Section`s by slug prefix via `zine.SectionFilter(sections)`. [ADR-0019](../../../docs/adr/0019-hex-content.md), [content-loader.md](doc-8%20-%20hex-content-Loader-Spec.md), provider-boot.md (wiki repo) |
| OPEN-3 | `Site.Build` input | **`[]content.Page`** — the provider owns loading; `Site` stays pure. engine.md (wiki repo) |
| OPEN-4 | `hex/mcp` client sniffing location | **`hex/mcp` opt-in** `Options.SniffClient` (not `hex/web`). [ADR-0021](../../../docs/adr/0021-hex-mcp.md) |
| OPEN-5 | Theme asset manifest vs engine hashing | ~~**Engine hashes assets by default** (no build step); `theme.toml` `asset_manifest` is an optional escape hatch for external bundlers.~~ **SUPERSEDED by decision-11:** hex does not hash, bundle or manifest assets; that belongs to the project's own frontend build. |
| OPEN-6 | `SectionView.Grid` hint | **Dropped.** Engine passes the full section `Entries`; the theme decides layout. theme.md (wiki repo) |
| OPEN-7 | Theme partial ownership | **Default theme provides all** templates + partials; overlays replace a subset via `Overlay`; the engine ships no partials. theme.md (wiki repo) |
| OPEN-8 | Dev "no-hash" asset mode | ~~**Yes** — `theme.Options{Dev:true}` / `ZINE_DEV=1` disables hashing and serves `no-cache`; never on in prod.~~ **SUPERSEDED by decision-11:** no engine hashing exists; served assets are unhashed and revalidate (no-cache). |
| OPEN-9 | `/search-index.json` body budget | ~~**4000 bytes**, truncation; configurable later.~~ **SUPERSEDED by decision-10 (itself superseded by decision-11):** index v2 with a per-doc body cap and a configurable budget (default 256 KiB; `[search] index_budget`); the surviving index-v2 payload behavior is owned by decision-11/ADR-0023. |

---

## Deferred (not P0)

- Standalone `cmd/` binary (Hugo-style `init/new/serve/build`) — Track 3.
- Static-site export.
- User-uploadable / marketplace themes, hot-reload, theme layout params beyond tokens.
- Per-page theme switching / A-B.
- Search ranking tuning + non-sqlite drivers (meilisearch, elasticsearch).
- PDF export.
- `hex/view` layout helpers + extensible goldmark (small, optional; engine doesn't use `hex/view`).
