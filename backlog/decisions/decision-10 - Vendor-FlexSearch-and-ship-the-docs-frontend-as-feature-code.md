---
id: decision-10
title: 'Vendor FlexSearch and ship the docs frontend as feature code'
date: '2026-12-05T00:00:00Z'
status: superseded
---
> **Superseded by decision-11 / ADR-0023.** Vendoring and engine-embedded
> assets were the wrong shape: the frontend is generator scaffolding, hex
> embeds nothing, and hex's own site lives in docs/wiki as a release
> artifact. The index v2 payload and widget behavior survive; the bundles
> and embedding do not.

> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

../wiki's docs experience depends on a client-side command palette: a
⌘K dialog backed by FlexSearch over /search-index.json, plus smaller
widgets (theme toggle, code copy, TOC scroll-spy). hex/wiki shipped only
the server-rendered /search page.

hex has no npm/esbuild step by design — themes are embedded assets built
by `go build` — so the palette needed either a hand-written scorer or a
vendored engine bundle. A hand-written substring scorer is *not*
UX-equivalent: no forward/prefix tokenization (typing "conf" should find
"configuration"), no per-field document scoring, weaker multi-term
relevance.

The plan's OPEN-9 also capped /search-index.json at 4000 bytes with short
keys — shaped for a server page, not a client corpus.

## Decision

Accepted (2026-12-05):

1. **Vendor FlexSearch 0.8.212** (Apache-2.0, 52 KB browser bundle) as an
   engine asset under `wiki/render/assets/vendor/`, with a NOTICE.md,
   the upstream LICENSE, and a THIRD_PARTY_NOTICES.md entry. It is not a
   Go dependency and requires no toolchain; updates are a documented
   file swap.
2. **Ship the frontend as feature code**: `search.js` (palette),
   `widgets.js` (theme toggle, code copy, TOC scroll-spy), and the
   palette partial + styles live in the engine's built-in assets and the
   default theme. Theme overlays may replace any of it (same-path
   override; the vendored engine is inherited).
3. **Index v2**: `{id, url, title, summary, aliases, tags, infobox,
   body}` with a ~1200-char body cap per document and a configurable
   budget (default 256 KiB, `[search] index_budget` in wiki.toml).
   Static builds emit directory-style URLs; serve emits bare slugs.
   This supersedes OPEN-9.
4. **Triggers**: ⌘K / Ctrl-K, `/` (when not typing in a field), and any
   `[data-search-open]` button. The server-rendered `/search` page stays
   as the no-JS fallback.

## Consequences

- The widget suite is part of the wiki feature, not app personality —
  consistent with the engine living in the framework (ADR-0022).
  Site-specific whimsy (typewriter, konami) does not ship; overlays can
  add it.
- Palette behavior is tested at the Go level (index shape, URL modes,
  budget, asset serving, markup presence); the JS itself is verified
  manually in a browser — there is no JS test harness in this repo, by
  the same no-toolchain rule.
- doc-6's OPEN-9 (4000-byte budget) is annotated as superseded.
- Future JS growth (e.g. more widgets) should follow the same pattern:
  small vendored-free vanilla modules in wiki/render/assets, or a vendored
  bundle with the same NOTICE/license/tracking discipline.
