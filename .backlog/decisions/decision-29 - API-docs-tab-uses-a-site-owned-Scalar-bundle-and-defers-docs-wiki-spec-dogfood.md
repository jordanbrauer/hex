---
id: decision-29
title: API docs tab uses a site-owned Scalar bundle and defers docs/wiki spec dogfood
date: '2026-12-16T22:58:00Z'
status: accepted
---
## Context

TASK-100 adds an optional top-level API tab to the site theme fed by the
OpenAPI document emitted by `hex/model/http` (TASK-99, ADR-0029/0030). Two
choices needed recording: the client-side renderer and whether hex's own
`docs/wiki` project should configure a spec.

## Decision

- **Config:** the content `site.toml` may declare `[api] spec = "..."`. A local
  path resolves relative to the content tree and is copied/served at
  `/api/openapi.json` (or `openapi.yaml`); an http(s) URL is fetched directly by
  the browser. Empty/unset disables the API page, spec artifact, and nav tab.
- **Renderer:** the API UI is a site-owned Vite bundle using Scalar
  (`@scalar/api-reference`) in `resources/js/api.js` (with its stylesheet built
  to `assets/css/api.css`), loaded by the theme's `api.html` through `asset()`.
  hex embeds no theme, frontend, or CDN URL; `docs/wiki` and `examples/wiki`
  own their frontend dependencies and lockfiles.
- **docs/wiki dogfood:** explicitly deferred. hex's own documentation publishes
  no app HTTP/OpenAPI surface (the framework is a library and CLI; model HTTP
  surfaces are consumer-app owned), so there is no real spec to commit there.
  `docs/wiki/theme` and its frontend still ship the `api.html` template,
  conditional header tab, and Scalar bundle; `docs/wiki/README.md` documents
  the tab pattern and how to enable it. `examples/wiki` mirrors the pattern
  end-to-end with a committed `content/openapi.json` and `[api]` config, so the
  page/spec artifact path is exercised by `just example-site` and tests.

## Consequences

- Consumers opt in with one `site.toml` table plus their theme/frontend
  template wiring; nothing is generated or fetched at build time for URL specs,
  and local specs stay hermetic.
- The pipeline stays path-agnostic (no `docs/` special cases) and preview and
  export read the same resolved `site.API` through the shared docs profile.
- Enabling the API tab in `docs/wiki` later only requires adding a spec file and
  the `[api]` key; full model/API user docs remain TASK-196.
