---
id: TASK-71
title: 'wiki: GET /api/graph — link-graph adjacency endpoint'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T21:20:00Z'
labels:
  - feature
  - wiki
  - site
milestone: m-3
dependencies: []
ordinal: 71000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
WIKI-FEATURE (not framework; nothing in hex/web). Engine side only — a client-side graph visualization is a separate docs-site concern and is OUT of scope here.

Deliverables:
1) `hex site build` writes `graph.json` alongside `search-index.json` in the output: `{"nodes":[{"slug","title","section"?}],"links":[{"source","target"}]}` derived from Entry.Outgoing (resolved wikilinks), excluding red links and self-links; dedupe links; stable ordering (title/slug) so output is deterministic.
2) `site/provider` serves the same payload at `GET /api/graph` for served sites (no-cache), sharing one encoder with the build path so the two cannot drift.
3) Black-box tests: payload shape and determinism, dedupe, red-link exclusion, provider route returns the same JSON as the build artifact for the same content, and build output contains graph.json.

Keep it small; no JS/theme changes. Renamed package/CLI names apply (hex/site, hex site build).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex site build writes graph.json alongside search-index.json with nodes {slug,title,section?} and links {source,target} derived from Entry.Outgoing, excluding red links and self-links, deduped, deterministically ordered
- [x] #2 site/provider serves the same payload at GET /api/graph for served sites (Cache-Control: no-cache), sharing one encoder with the build path so the two cannot drift
- [x] #3 Black-box tests cover payload shape and determinism, link dedupe, red-link and self-link exclusion, build output containing graph.json, and the provider route returning the same JSON as the build artifact for the same content
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add site/graph.go: Graph/GraphNode/GraphLink types plus Site.Graph and Site.GraphJSON, the single encoder both paths use (nodes ordered by title then slug, links from Entry.Outgoing excluding self-links and unknown/red targets, deduped, sorted).
2. Write graph.json from `hex site build` via built.GraphJSON, beside search-index.json; mention the artifact in long.md and regenerate docs/man.
3. Mount GET /api/graph in site/provider with Cache-Control: no-cache, serving snap.site.GraphJSON() from the per-request snapshot.
4. Add site/testdata/graph fixtures (duplicate links, a red link, a self-link, a sectioned page) and site/graph_test.go black-box tests for shape, ordering, determinism, dedupe, red-link/self-link exclusion.
5. Add build_test coverage that graph.json exists and equals site.Build's GraphJSON, and provider_test coverage that GET /api/graph matches the exported graph.json byte for byte for the same content.
6. Verify: gofmt, go build, go vet, go test -race; just bin, build examples/wiki and inspect graph.json, serve --dev and curl /api/graph.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented the site engine's link graph and both serving paths (names post-TASK-77: hex/site, hex site build|serve).

What was built:
- site/graph.go: Graph{Nodes, Links} / GraphNode{slug,title,section?} / GraphLink{source,target}, plus Site.Graph() and Site.GraphJSON(). Nodes are every entry ordered by lower(title) then slug; links come from Entry.Outgoing, skipping self-links and targets that are not entries, collapsing duplicate source/target pairs, sorted by source then target. Red links never appear because unresolved wikilinks land in Entry.Missing, not Outgoing. GraphJSON is the single encoder both paths call, so the artifact and the route cannot drift. Outgoing is contractually deduped/resolved; the dedupe, dangling-target, and node-sort steps are documented as contract guards on the public payload.
- cmd/hex/app/command/site/build: writes graph.json (built.GraphJSON) right after search-index.json; long.md now lists /graph.json and explains the /api/graph equivalence, and docs/man was regenerated with `go run ./cmd/hex gen-man` (idempotent).
- site/provider: mounts GET /api/graph in mount(), resolving the per-request snapshot (so Reload swaps the payload atomically like every other route), and returns it with Cache-Control: no-cache and Content-Type: application/json. Provider package doc updated; site package doc now mentions the link graph.
- Tests (all black-box): site/testdata/graph/{home,alpha,guides/beta,dupes/one,dupes/two}.md fixtures carry duplicate wikilinks, a red link, a self-link, and two same-title orphans; site/graph_test.go pins the wire shape independently of the production structs and covers shape/ordering, dedupe, red-link + self-link exclusion (with fixture guards), and determinism (two calls + a fresh rebuild). cmd/hex/.../build/build_test.go asserts graph.json exists and equals site.Build(...).GraphJSON(). site/provider/graph_test.go asserts GET /api/graph is byte-identical to the graph.json produced by build.Export for the same content, plus status/headers.

Evidence:
- `just bin`; `./hex site build examples/wiki/content --theme examples/wiki/theme --assets examples/wiki/public --out /tmp/graph-out2` -> graph.json beside search-index.json: keys [links nodes], 4 nodes (section omitted on unsectioned pages, e.g. /welcome has section reference), 6 links, node order title-then-slug, link order source->target, 0 self-links, 0 duplicates, 0 dangling targets.
- `./hex site serve examples/wiki/content --theme examples/wiki/theme --dev --addr 127.0.0.1:18101` + `curl --max-time 3 /api/graph` -> 200 OK, Cache-Control: no-cache, Content-Type: application/json; `cmp` against the built graph.json -> identical.
- Gates: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./... green (exit 0). golangci-lint is not installed locally, so lint is deferred to CI; `just man-check` only reports "stale" because docs/man is diffed against HEAD while the change is uncommitted (re-running gen-man produces no further diff).

Bookkeeping: TASK-71 shipped with no acceptance criteria, so three were added, each verbatim from the ticket's numbered deliverables, to make completion checkable.

Review: two rounds by independent reviewer subagents. Round 1: 4/4 rows PASS, 0 blocking findings (nits about unreachable guard branches, missing duplicate-title fixture, a missing self-link fixture guard, and package-doc coverage). Round 2: 4/4 rows PASS, 0 blocking findings. Round-2 non-blocking nits were then applied (fixture rename to dupes/{one,two} to avoid a slug/title collision, doc rewraps, "node-and-edge" wording, /api/graph added to the in-flight Reload race test, unused Info field dropped), and the full gate suite above was re-run green on the final tree.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/site now builds a link graph (site/graph.go: Graph/GraphNode/GraphLink + Site.Graph/GraphJSON). `hex site build` writes it as graph.json beside search-index.json, and site/provider serves the identical bytes at GET /api/graph with Cache-Control: no-cache. Both paths call the one encoder, so they cannot drift. Black-box tests cover shape/order, dedupe, red-link and self-link exclusion, determinism, the build artifact, and route-vs-artifact byte equality.
Why: the docs engine exposed outgoing links and backlinks per entry but no site-wide adjacency payload, so consumers (search UIs, graph views, MCP clients, static hosts) had to scrape rendered pages.
Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./... green (exit 0); built binary on examples/wiki produced graph.json (4 nodes / 6 links, sorted, no self-links, duplicates, or dangling targets) and a --dev served site returned 200 + no-cache + application/json from /api/graph byte-identical to the artifact; gen-man idempotent. golangci-lint unavailable locally (deferred to CI).
Risks: the graph is computed per request from the immutable snapshot (O(entries + links)); fine for docs-sized corpora but not cached. Static builds expose graph.json at the site root while served sites expose /api/graph (no /graph.json alias by design). The provider route path is fixed, not config-driven.
<!-- SECTION:FINAL_SUMMARY:END -->
