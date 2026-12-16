---
id: TASK-88
title: 'docs/wiki + examples/wiki theme: surface stats (index + /stats)'
status: Done
assignee: []
created_date: '2026-12-06T20:05:00Z'
updated_date: '2026-12-06T23:59:00Z'
labels:
  - site
  - docs
  - frontend
milestone: m-5
dependencies: []
ordinal: 88000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From decision-12: dogfood the provider /stats route. docs/wiki index shows reader-facing signals (freshness meter, wanted/red links, counts) with empty-state hiding; /stats renders full detail (freshness, expired + staleness, owners, wanted). examples/wiki mirrors the same arrangement.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki index renders the reader-facing stats; empty corpora hide the sections.
- [x] #2 docs/wiki /stats page renders the full detail from Stats.
- [x] #3 examples/wiki mirrors both, with theme/render tests.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add freshness meter + wanted/red-link rows with empty-state hiding to docs/wiki theme index.
2. Add docs/wiki theme stats.html rendering the full site.Stats detail with per-section hiding.
3. Mirror both templates in examples/wiki with its own wording.
4. Mirror the structure in site/render/testdata fixtures; add render tests for presence and hiding (index + stats, empty and non-empty corpora).
5. Extend the examples/wiki build test with stats index and stats page assertions.
6. Build both frontends (npm ci + npm run build) and confirm Tailwind emits the new utility classes.
7. Build docs/wiki with just bin, verify stats/index.html + index hiding and /stats detail.
8. Run gofmt, go build, go vet, go test -race; independent reviewer; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built the theme-side stats presentation for the dogfood docs site and the example wiki; no engine, renderer, or provider changes (the data contract from TASK-87 was sufficient).

What landed:
- docs/wiki/theme/templates/index.html: keeps the corpus counts and adds a link to /stats, a compact proportional freshness meter (verified/expired/unverified segments + counts + overall FreshnessPct) guarded by {{if or .Stats.Verified .Stats.Expired}}, and a wanted-pages row of red-link targets guarded by {{if .Stats.WantedTargets}}.
- docs/wiki/theme/templates/stats.html (new): full detail from StatsPageView — corpus counts, freshness meter/legend with the overall % verified, expired pages with DaysStale and the expired month, top owners with AuthorCount, and wanted targets. Every bucket is its own guarded section; an all-empty corpus renders counts plus a data-stats-empty note, never empty lists or a zeroed meter.
- examples/wiki: same structure with its own wording (Missing pages, Stale pages, Page owners, 25% verified), built from the demo corpus (owners + one expired one verified, no red links).
- site/render/testdata/theme: fixture templates mirror the structure with semantic class hooks. New black-box tests pin the index meter + wanted targets with data, index hiding for an empty corpus and for a non-empty unverified/no-red-link corpus, stats hiding of empty sections, and singular grammar for 1 entry / 1 red link / 1 author / 1 day stale / 1 red-link target. Existing empty-corpus and complete-stats tests updated to the guarded structure.
- cmd/hex build test: TestExport_exampleSiteBuilds now asserts the example index surfaces the freshness meter, hides the wanted row, links /stats, and that stats/index.html carries freshness, expired + staleness, owners, and counts while hiding the empty wanted/empty-state sections.
- Tailwind only: no CSS files edited. Both frontends rebuilt with npm ci + npm run build; public/css/app.css contains text-emerald-600, bg-emerald-500, text-red-600, bg-red-500, bg-muted, tracking-tighter, gap-x-{3,4,5}, gap-y-{1,2}, h-2.5, w-2.5 (verified by grep).

Evidence (just bin; never the Homebrew hex):
- ./hex site build docs/wiki/content --out /tmp/docs-stats: stats/index.html exists with counts (3 entries, 2 tags, 2 links, 0 red links) + data-stats-empty; index has the counts + /stats link and no data-stats-* rows. The real docs corpus has no verified_until, owners, or red links, so this is the empty-state path.
- ./hex site build examples/wiki/content --out /tmp/examples-stats: index shows data-stats-freshness (1 verified · 1 expired · 2 unverified, 25% verified), no wanted row; stats/index.html shows freshness, Stale pages (1070 days stale), Page owners (@jorb, 1 author maintains these pages.), and no wanted/empty sections.
- ./hex site build site/provider/testdata/content --theme docs/wiki/theme --assets docs/wiki/public --out /tmp/all-stats: all four sections populated — freshness meter (1/1/3, 20% verified), Expired pages (Stale Notes, 2531 days stale, expired Jan 2020), Owners (2 authors, @jorb/@org/platform), Wanted pages (1 red-link target, Nowhere Land), and the counts row says 1 red link.
- Singular paths checked in a one-page corpus: 1 entry · 1 tag · 1 link · 1 red link, 1 author maintains, 1 day stale, No page exists for 1 red-link target.

Deliberate limitation (recorded, not widened): html/template has no arithmetic and the renderer exposes no percentage helper, so per-bucket numeric percentages would need a new site/render func or a Stats method — out of this ticket's theme-only scope. The shipped stats page conveys the distribution with the proportional 24-cell meter, per-bucket counts/legend, and the overall FreshnessPct ('20% verified').

Gates: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... green across all packages. golangci-lint cannot typecheck locally (stale toolchain), so lint is CI's job. docs/man unchanged (no cobra help touched).

Review: round 1 independent reviewer = 3/3 ACs PASS, one blocking grammar finding (singular counts). Round 2 found the stats-page counts line missed by the first fix; every singular/plural path was then guarded and a regression test added. A focused verification pass confirmed the round-2 fix renders correctly in both real themes, the new test fails if any guard is removed, scope is theme/tests only, and all gates are green.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: docs/wiki and examples/wiki gained an index freshness meter + wanted-target row (empty-state hidden) and a new stats.html rendering the full Stats detail (freshness distribution, expired entries with DaysStale, owners/authors, wanted targets, counts), with every empty bucket hidden and an explicit empty-state note. The site/render fixture theme mirrors the structure, adding black-box tests for presence, hiding, and singular grammar; the examples/wiki build test pins the real example output. No engine, renderer, provider, CSS, or dependency changes.

Why: decision-12 makes docs/wiki the dogfood site for the provider-owned /stats route — readers see maintenance signals inline and the full detail at /stats — and examples/wiki teaches the same arrangement.

Verification: gofmt clean, go build, go vet, go test -race ./... green; both frontends built and the new Tailwind utilities are present in public/css/app.css; just bin builds proved docs (all sections hidden + empty-state note), examples (freshness/owners/staleness, wanted hidden), and a fully populated fixture corpus (all four sections, 1 red link, 2531 days stale).

Risks: per-bucket numeric percentages are not rendered (template arithmetic unavailable; theme-only scope) — the meter, per-bucket counts, and overall FreshnessPct convey the distribution; index count labels for entries/tags/links remain unpluralized for a one-item corpus (not reachable in the shipped corpora). golangci-lint deferred to CI.
<!-- SECTION:FINAL_SUMMARY:END -->
