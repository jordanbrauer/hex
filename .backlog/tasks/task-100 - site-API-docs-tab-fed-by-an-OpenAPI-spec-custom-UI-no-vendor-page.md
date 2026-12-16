---
id: TASK-100
title: 'site: API-docs tab fed by a model OpenAPI spec (custom UI)'
status: Done
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T23:11:00Z'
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
- [x] #1 site.toml can declare an api spec source; the theme renders an API tab only when set and hides it cleanly otherwise.
- [x] #2 The API page renders the spec with a site-owned frontend renderer (no hard-coded CDN dependency required by hex), and hex gen docs emits the page + spec artifact.
- [x] #3 docs/wiki dogfood decision is recorded and implemented (or explicitly deferred with the tab pattern documented); examples/wiki mirrors.
- [x] #4 Frontend build (pnpm) regenerates CSS/JS including any new renderer assets; no committed public/ output.
- [x] #5 Tests/build evidence: configured spec renders, unconfigured tab absent, static build contains the spec and page.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add [api] spec config + local/URL resolution to site/sitecfg and site.API on site.Site
2. Wire renderer API page, conditional nav/tab data, graph node, and theme/fixture templates
3. Emit API page + spec artifact in site/export and serve /api routes in site/provider (app + profile/preview)
4. Add site-owned Scalar frontend bundle to docs/wiki and examples/wiki; configure example spec and record docs/wiki dogfood deferral decision
5. Add black-box tests (sitecfg, render, export, preview, gen docs) and verify gates/docs-site/example-site/lint
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented optional API docs tab on the shared site/export/preview/profile path.

What changed:
- site.API + site/sitecfg.ResolveAPISpec: content site.toml [api] spec accepts a local path (relative to content dir or content fs.FS; .json/.yaml -> /api/openapi.json|yaml) or an http(s) URL (loaded by browser, no local artifact). Unset disables everything. App provider config namespace also exposes [api] spec (site.cue/site.toml), resolved per snapshot in Boot/Reload (no file I/O in Register).
- site/render: APIPage/APISlug, APIPageView, BaseView.API gated on Enabled + HasPage("api"), renderer.API method, graph node when configured; existing map-root/view bundle contracts preserved.
- site/export writes api/index.html + local spec artifact when configured and theme has api.html; site/provider + preview mount /api and /api/:file (themed 404 when unconfigured/missing template; HTML headers on fallback), redirect validation reserves /api.
- docs/wiki and examples/wiki: api.html templates, conditional header API tab, resources/js/api.js bundling @scalar/api-reference (no CDN), Vite api input and relative base (base "./", modulePreload false) so lazy Scalar chunks/CSS resolve beside any asset_prefix; lockfiles updated.
- Dogfood decision recorded in decision-29 and docs/wiki/README: docs/wiki ships the pattern but defers [api] spec (no app HTTP/OpenAPI surface of its own); examples/wiki mirrors end-to-end with committed content/openapi.json + [api] spec and just example-site asserts api/index.html + api/openapi.json. ADR-0028 page roster includes api. gen docs help mentions API artifact.
- Tests added across sitecfg (local/YAML/FS/URL/unset/missing/empty/unsupported), profile, render (configured/unconfigured/no-template), export (page+spec/tab/remote/missing/docs deferred/example), preview (served page+spec/unconfigured 404/remote/export parity), provider (app-kernel config + 404 content type), gen docs (static+serve), redirect /api reserved.

Verification:
- gofmt -l . clean; go build ./...; go vet ./...
- go test -race ./...: all packages pass
- just lint: 0 issues (fmt-check, lua-check, man-check, golangci-lint)
- just docs-site: OK (dist/wiki has no api/ artifact, emits assets/js/api.js + assets/css/api.css)
- just example-site: OK (dist/wiki-example/api/index.html + api/openapi.json present; spec matches committed fixture)
- Built preload helper uses new URL(dep, importerUrl) and mapDeps entries are relative ("../css/api.css"), no root-absolute /css or /assets preload URLs.

Review: round 1 independent subagent 5/5 AC table, 2 blocking findings (provider /api/:file fallback headers; Vite base-prefixed preload URLs) fixed. Round 2 verified provider fix and found the remaining preload CSS URL defect; fixed with Vite base "./" + modulePreload false and verified in rebuilt dist chunks (relative mapDeps, helper new URL). All gates re-run green after fixes.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the optional site API-docs tab fed by an OpenAPI document: [api] spec in content site.toml (local path or http(s) URL), renderer API page/nav gating, export and preview support, site-owned Scalar frontend bundles in docs/wiki and examples/wiki (no CDN), docs/wiki dogfood deferral recorded (decision-29) with examples/wiki mirroring the configured pattern, plus black-box tests and build assertions. Verification: gofmt, go build, go vet, go test -race ./..., just lint (0 issues), just docs-site, just example-site. Risks: none known; docs/wiki [api] configuration remains deliberately deferred until hex has a published app API spec.
<!-- SECTION:FINAL_SUMMARY:END -->
