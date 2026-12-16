---
id: TASK-100
title: 'site: API-docs tab fed by a model OpenAPI spec (custom UI)'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - site
  - frontend
  - openapi
milestone: m-14
dependencies: []
ordinal: 100000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The API-docs UI is ours: an optional top-level "API" tab in the site theme rendering the OpenAPI document emitted by the model HTTP adapter with a site-owned frontend library (Scalar/Redoc/etc.), consistent with decision-11 (hex embeds nothing). Scope: site.toml [api] spec source (local file/URL), nav tab only when configured, client-side page, hex gen docs copies/serves the spec artifact, docs/wiki dogfood decision, examples/wiki mirror, frontend build wiring, hidden when unconfigured.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site.toml can declare an api spec source; the theme renders an API tab only when set and hides it cleanly otherwise.
- [ ] #2 The API page renders the spec with a site-owned frontend renderer (no hard-coded CDN dependency required by hex), and hex gen docs emits the page + spec artifact.
- [ ] #3 docs/wiki dogfood decision is recorded and implemented (or explicitly deferred with the tab pattern documented); examples/wiki mirrors.
- [ ] #4 Frontend build (pnpm) regenerates CSS/JS including any new renderer assets; no committed public/ output.
- [ ] #5 Tests/build evidence: configured spec renders, unconfigured tab absent, static build contains the spec and page.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Per ADR-0029/doc-13 and owner decision 2026-12-16: the spec comes from the model HTTP adapter (Echo + programmatic OpenAPI 3.1, TASK-99), not Huma. Site work remains after that adapter.
<!-- SECTION:NOTES:END -->
