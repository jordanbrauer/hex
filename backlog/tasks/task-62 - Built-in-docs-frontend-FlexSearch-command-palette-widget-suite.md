---
id: TASK-62
title: 'Built-in docs frontend: FlexSearch command palette + widget suite'
status: Done
assignee: []
created_date: '2026-12-05T17:22:00Z'
updated_date: '2026-12-05T18:09:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 62000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Port ../wiki's client experience into the feature itself (decision: widgets are feature code, not app code): vendored FlexSearch 0.8.212 bundle served as an engine asset; command palette (search.js) with ⌘K / "/" / button triggers, tag: filters, mark highlighting, keyboard nav, lazy index warm-up, and a fallback scorer if the engine asset is missing; widgets.js with light/dark/system theme toggle (anti-FOUC inline script), code-block copy buttons, and TOC scroll-spy; /search-index.json v2 (id/url/title/summary/aliases/tags/infobox/body) with per-doc body cap and a configurable budget (default 256 KiB, supersedes OPEN-9's 4 KB), static builds emitting directory-style URLs; bundled into the default theme with overlay-replaceable assets.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Superseded in intent by milestone m-4 (TASK-63..70): the frontend is docs/wiki's project, not engine code. The markup/index-v2 work here remains; the wiki/frontend npm project and engine asset embedding are removed by TASK-67.
<!-- SECTION:NOTES:END -->
