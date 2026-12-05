---
id: TASK-71
title: 'wiki: GET /api/graph — link-graph adjacency endpoint'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T21:11:00Z'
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
