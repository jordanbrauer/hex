---
id: TASK-180
title: 'cli/docs: keep gen docs, export and preview on the unified pipeline'
status: To Do
assignee: []
created_date: '2026-12-15T17:43:00Z'
labels:
  - cli
  - docs
  - site
  - feature
milestone: m-13
dependencies:
  - TASK-178
  - TASK-179
type: feature
ordinal: 180000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Adapt hex gen docs, site/export and site/preview to the unified view/docs profile. Preserve docs/wiki source, dist/wiki output contract, flags (--dir/--out/--title/--theme/--assets/--serve/--watch/--dev/--addr/--mcp), staged asset preservation, preview reload, and docs/man isolation; decide and implement hook/block parity between served app and static export per TASK-176.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex gen docs still defaults to docs/wiki/content and writes the dist/wiki artifact with the existing routes, assets, search-index.json, graph.json, redirects, stats and 404 contract.
- [ ] #2 Export and preview use the unified view/docs profile and agree on Markdown/frontmatter/theme/hook/block behavior; preview watches the relevant source files.
- [ ] #3 docs/man remains exclusively gen man output and is never read or written by the docs pipeline; hex make docs scaffold and frontend embed patterns are updated if needed.
- [ ] #4 Tests cover export/preview parity, hooks/blocks in artifact/serve paths, asset preservation, flags/defaults and docs/wiki + examples/wiki builds.
- [ ] #5 go test -race, just docs-site, just example-site, just lint/man-check and CI docs gates pass.
<!-- AC:END -->
