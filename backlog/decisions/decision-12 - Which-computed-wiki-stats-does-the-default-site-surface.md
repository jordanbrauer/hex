---
id: decision-12
title: 'Which computed wiki stats does the default site surface?'
date: '2026-12-05T00:00:00Z'
status: accepted
---
> **Renamed (decision-13, TASK-77):** `hex/wiki` → `hex/site`, `hex wiki` → `hex site`,
> `wiki.toml` → `site.toml`, `--wiki-*` → `--hex-*`; this record keeps its original names.

## Context

The engine computes more corpus data than the docs/wiki theme renders.
`wiki.Stats` carries Entries, Tags, CrossLinks, DeadLinks, AuthorCount,
TopOwners, Verified/Expired/Unverified counts, ExpiredEntries,
WantedTargets, and Stats.MakeFreshnessBar(); each entry carries
verification state (rendered), backlinks (rendered), owner, and infobox
(rendered).

The docs/wiki index currently shows only Entries / Tags / CrossLinks /
DeadLinks counts. ../wiki's index rendered all of it: a freshness meter,
the top-owners leaderboard, an expired-pages list, and wanted (red-link)
targets.

Every surfaced stat is a maintenance signal for a docs team — but each
also adds index-page noise and implies the content is curated
(owners/verification are often empty in smaller projects).

## Decision

**Everything stays in the API; `/stats` is a provider route; the theme
decides presentation — and docs/wiki dogfoods it.**

1. **Engine/API:** `Stats`, `FreshnessBar()` and the per-entry data remain
   complete. Nothing is removed or narrowed; consumers can render any
   subset.
2. **Provider:** `hex/site`'s provider owns a `/stats` route, emitted by
   both `serve` and `build` like any other page. Themes override its
   template; having the route is not optional per-theme plumbing.
3. **docs/wiki (dogfood):** the index surfaces the reader-facing signals
   for visitors — freshness meter and red links (empty-state hidden) plus
   the existing counts — and `/stats` renders the full detail: freshness
   distribution, expired pages with staleness, top owners/authors, and
   wanted targets.
4. **examples/wiki** mirrors the same arrangement so the example and the
   real site teach the same pattern.

Rejected: index-minimal / stats-only (hides actionable signals from
readers) and theme-only stats (every project re-invents the route).

## Consequences

- New tasks (created from this record): provider `/stats` route +
  template contract + tests (serve/build parity); docs/wiki index +
  `/stats` theme work; examples/wiki mirror.
- `hex site build` emits `stats/index.html`; link rewriting and the graph
  include it like any other route.
- Empty-state rules are theme-level: no `verified_until` pages → meter
  hidden; no red links → list hidden; no owners → leaderboard hidden.
- Engine tests unchanged; theme/render tests assert presence + hiding.
## Consequences

- Whatever is chosen lands in the docs/wiki theme (and mirrored in
  examples/wiki), with renderer/theme tests.
- Unchosen signals stay available to consumers via `Site.Stats()` and
  `Site.FreshnessBar()` — no engine change either way.
- If a `/stats` page is chosen, it becomes a provider route plus a theme
  template, and `hex site build` emits it like any other page.
