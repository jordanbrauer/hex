---
id: TASK-87
title: 'Site provider: /stats route + template contract'
status: Done
assignee: []
created_date: '2026-12-06T20:05:00Z'
updated_date: '2026-12-06T23:47:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies: []
ordinal: 87000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From decision-12 (accepted 2026-12-06): hex/site provider owns a /stats route emitted by both serve and build (like tags/lexicon), rendering the complete Stats: freshness distribution, expired entries with staleness, top owners/authors, wanted targets. Themes override the template; the route itself is provider-owned, not per-theme plumbing. Keep Stats() complete; no engine narrowing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 serve and build both expose /stats with identical data; build writes stats/index.html.
- [x] #2 Graph + link rewriting include the route; search index excludes it or marks it non-indexable (settle explicitly).
- [x] #3 Black-box tests: route renders, empty-state data does not error, theme override works.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. site/render: add Stats()/StatsPageView + stats constants, HasPage-guarded theme contract, and Renderer.Graph/GraphJSON that merge the provider-owned /stats node when the theme renders it.
2. site/graph: add Graph.WithNodes + Graph.JSON (single encoder) so render can extend the payload without duplicating encoding.
3. site/provider: mount GET /stats rendered through the snapshot renderer with the HasPage guard (404 + themed not-found without the template) and serve /api/graph through the renderer.
4. cmd/hex build: write stats/index.html (guarded by HasPage) and graph.json via the renderer.
5. Settle search index: only content entries are indexed; /stats is explicitly excluded (documented + asserted).
6. Fixtures: stats.html in site/render + site/provider + cmd/hex build fixture themes; /stats root-relative link in site/testdata/links.
7. Black-box tests: route renders populated stats, empty corpus does not error, theme override, HasPage guard, build emits stats/index.html, search index excludes, graph includes node, link rewrite preserves /stats.
8. Verify: gofmt, go vet, go test -race ./..., just bin + real site build grep, then independent review.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built the provider-owned /stats page and settled every contract it touches.

What landed:
- site/render: StatsPage="stats", StatsSlug="/stats", Stats(w) + StatsPageView{BaseView, site.Stats, Freshness site.FreshnessBar (24-cell default)}. The view carries the complete Stats — no engine narrowing. Renderer.Graph()/GraphJSON() extend the corpus graph with the /stats node when HasPage("stats") is true, via new site.Graph.WithNodes + Graph.JSON (one encoder; Site.GraphJSON delegates).
- site/provider: GET /stats mounted on the snapshot renderer like /tags and /lexicon. Guard: a theme without a "stats" template gets 404 + the themed not-found page (route still exists, never a 500) and no graph node. /api/graph now encodes through renderer.GraphJSON. Provider package doc records the route, guard, and search rule.
- cmd/hex site build: writes stats/index.html under the same HasPage guard and graph.json through renderer.GraphJSON; build/serve help text mention the page and docs/man was regenerated (idempotent).
- Search index settled explicitly as excluded: it indexes content entries only; /stats is a maintenance report with no title/summary/body to search. Documented on SearchIndexJSON and asserted in render + provider tests.
- Link rewriting: only relative *.md links are rewritten. A root-relative [stats](/stats) link passes through untouched and resolves against stats/index.html; asserted in site/linkrewrite_test.go and the build test.
- Graph: /stats is a node (title "Stats") with no edges; node only when the theme can render the page, so graph.json/serve never list a page the build did not emit. Collision shadowing with an entry slug documented.

Fixtures: real testdata stats.html templates for site/render, site/provider, cmd/hex build themes, plus theme-brand-stats (override) and theme-bare (guard) fixture themes. No docs/wiki or examples/wiki presentation work (TASK-88); no engine default templates (decision-9/11).

Evidence:
- go test -race ./... green (gofmt -l ., go build ./..., go vet ./... clean); golangci-lint cannot typecheck locally, so just lint/check deferred to CI.
- just bin + ./hex site build site/provider/testdata/content --theme site/provider/testdata/theme --out /tmp/stats-demo: stats/index.html shows 5 entries, 1 verified · 1 expired · 3 unverified, 2 authors (@jorb, @org/platform), Stale Notes 2531 days stale, Wanted targets Nowhere Land, 24-cell bar; graph.json nodes end with {slug:/stats,title:Stats}; search-index.json has 5 content docs and no /stats.
- ./hex site serve on the same content/theme: GET /stats 200 text/html no-cache with the same data, main region byte-identical to the built page (pinned by TestProvider_statsRouteMatchesTheBuildArtifact); /api/graph byte-identical to graph.json.
- Theme without stats.html: serve 404 + themed not-found, build omits stats/index.html, graph omits the node (tests + CLI).
- Independent review: round 1 3/3 ACs PASS, 0 blocking; round 2 3/3 PASS, 0 blocking after applying the actionable nits (real fixtures, served-vs-built parity, /stats in the reload in-flight set, long.md + manpages, collision doc). Remaining nits are non-blocking (bar width now pinned by a test; theme override integration at provider layer not duplicated).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: site/render gained the stats page contract (Stats/StatsPageView, StatsPage/StatsSlug, freshness bar field) and the renderer-owned graph payload (Graph/GraphJSON + site.Graph.WithNodes/Graph.JSON). site/provider mounts GET /stats through the snapshot renderer, HasPage-guarded to a themed 404 without the template, and serves /api/graph through the renderer. hex site build writes stats/index.html under the same guard and encodes graph.json through the renderer. Search index stays content-only (settled exclusion); root-relative /stats links pass through markdown rewriting unchanged.

Why: decision-12 makes the provider own a /stats route for both serve and build so every project gets the complete Stats (freshness distribution, expired entries with staleness, owners/authors, wanted targets) without re-inventing the route, while themes own its presentation.

Verification: gofmt clean, go build, go vet, go test -race ./... green; just bin built the CLI and a fixture-theme build produced stats/index.html with all Stats groups, a /stats graph node, and no stats search document; serve returned the same stats data and byte-identical /api/graph vs graph.json. Independent review: 3/3 ACs PASS, 0 blocking findings across two rounds.

Risks: themes must ship stats.html for the page to exist (documented contract; otherwise 404/no export/no node). The renderer, not site.Site, now owns the shipped graph payload, so non-render callers using Site.GraphJSON get the corpus-only graph by design. docs/wiki and examples/wiki still need their stats presentation (TASK-88). golangci-lint is CI-only locally.
<!-- SECTION:FINAL_SUMMARY:END -->
