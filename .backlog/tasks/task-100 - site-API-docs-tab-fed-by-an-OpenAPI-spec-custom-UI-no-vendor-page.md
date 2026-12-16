---
id: TASK-100
title: 'site: API-docs tab fed by an OpenAPI spec (custom UI, no vendor page)'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:13:00Z'
labels:
  - site
  - frontend
  - openapi
milestone: m-7
dependencies: []
ordinal: 100000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-17 item 3. The docs UI is ours: a top-level "API" tab in the site theme next to the wiki pages, rendering an OpenAPI document with a frontend-rendered library (Scalar/Redoc/etc.) owned by the site project, consistent with decision-11 (hex embeds nothing; the site project owns its assets).

Scope: a site config key naming the spec source (local file/URL, e.g. site.toml [api] spec = "..."); provider/theme support to add the nav tab only when configured; a page that renders the spec client-side; `hex site build` copies/serves the spec artifact; docs/wiki dogfoods per decision-17 open item (consumer-only vs committed example spec vs site JSON endpoints) — settle that in the ticket before implementing the dogfood; examples/wiki mirrors; frontend build/Tailwind wiring; empty/unconfigured hides the tab.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site.toml can declare an api spec source; the theme renders an API tab only when it is set, and hides it cleanly otherwise.
- [ ] #2 The API page renders the spec with a site-owned frontend renderer (no hard-coded CDN dependency required by hex), and hex site build emits the page + spec artifact.
- [ ] #3 docs/wiki dogfood decision recorded and implemented (or explicitly deferred with the tab pattern documented); examples/wiki mirrors.
- [ ] #4 Frontend build (npm) regenerates CSS/JS including any new renderer assets; no committed public/ output.
- [ ] #5 Tests/build evidence: configured spec renders, unconfigured tab absent, static build contains the spec and page.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Related design context: decision-28 (operations/controllers across surfaces). Renderer choice and docs/wiki dogfood remain separate open items.

Per ADR-0029/doc-13, the API tab consumes the OpenAPI spec emitted by the model-action Huma HTTP adapter (TASK-99 reshaped); site work remains after that adapter.
<!-- SECTION:NOTES:END -->
