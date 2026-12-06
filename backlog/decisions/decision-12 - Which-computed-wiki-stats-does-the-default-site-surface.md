---
id: decision-12
title: 'Which computed wiki stats does the default site surface?'
date: '2026-12-05T00:00:00Z'
status: proposed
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

Pending. Options per signal:

1. **Freshness meter** (verified/expired/unverified bar + percentages).
   Pro: the single most useful "is this docs set healthy" glance; cheap
   (Stats.MakeFreshnessBar exists). Con: meaningless when no page uses
   `verified_until` (all unverified) — needs an empty-state rule.
2. **Expired-pages list** (ExpiredEntries with days stale). Pro: turns
   the meter into action. Con: long lists on stale corpora; could live
   behind a dedicated `/health` page rather than the index.
3. **Top-owners leaderboard** (TopOwners, AuthorCount). Pro: ownership
   visibility. Con: only meaningful with curated `owner:` frontmatter.
4. **Wanted targets** (WantedTargets aka red links). Pro: actionable —
   shows which pages authors link to but never wrote. Con: can be noisy
   during drafting.
5. **Detail: index vs dedicated page.** Any subset above can move to a
   `/stats` (or `/health`) route instead of bloating the landing page.

Proposal to react to: surface **1 and 4 on the index** (with empty-state
hiding), move **2 and 3 to a dedicated stats page**, and skip nothing at
the *engine* level (Stats stays complete; this is a theme decision).

## Consequences

- Whatever is chosen lands in the docs/wiki theme (and mirrored in
  examples/wiki), with renderer/theme tests.
- Unchosen signals stay available to consumers via `Site.Stats()` and
  `Site.FreshnessBar()` — no engine change either way.
- If a `/stats` page is chosen, it becomes a provider route plus a theme
  template, and `hex site build` emits it like any other page.
