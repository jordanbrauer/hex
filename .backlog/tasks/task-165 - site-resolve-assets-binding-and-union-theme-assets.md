---
id: TASK-165
title: 'site: resolve assets binding and union theme assets'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T21:44:00Z'
labels:
  - site
  - frontend
milestone: m-11
dependencies:
  - TASK-158
  - TASK-159
type: feature
ordinal: 165000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
site/provider currently requires a complete asset set and does not resolve the shared binding. Make it resolve optional "assets", union theme assets with the project frontend, and apply one precedence rule in both serve and build. An explicit Assets field wins.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/provider resolves "assets" when no explicit Assets is supplied and leaves the provider usable when neither exists.
- [x] #2 Theme assets and project frontend files are unioned with project frontend winning consistently in serve and build.
- [x] #3 The existing CLI assets loader and site build copy path use the same precedence.
- [x] #4 Tests cover explicit assets, shared binding, theme-only, frontend-over-theme and no-assets cases.
- [x] #5 gofmt, vet, build, race tests, docs-site and example-site are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add asset.Assets.WithFallback(Source) that preserves prefix/URLBase/cache/manifest, and black-box tests for primary-wins, fallback, and config preservation.
2. Fix sitecfg.LoadAssets precedence so the project frontend is primary and theme assets are the fallback; add a LoadAssets precedence test.
3. Resolve the asset set in site/provider at Boot (explicit Assets > "assets" binding > theme-only), union theme assets underneath, mount and pass URLs to the renderer; update package/config docs.
4. Add provider tests for explicit assets, shared binding, theme-only, frontend-over-theme and no-assets.
5. Update site/asset/web reference docs and provider ordering, then run gofmt, vet, build, test -race, docs-site, example-site and lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implementation:
- asset.Assets.WithFallback(Source) layers a fallback source under an existing set while preserving Prefix, URLBase, Immutable and the loaded manifest; a nil fallback is a no-op. Backed by a black-box test for primary-wins, fallback fill, config/manifest preservation and receiver immutability.
- sitecfg.LoadAssets is now project-frontend-primary with theme files as the fallback (the old unionFS helper and its theme-first order are gone), so serve and build share one precedence.
- site/provider.resolveAssets runs at Boot: explicit Assets, else the container's shared "assets" binding (hex/web/provider), else the theme's own assets alone; theme assets are always layered underneath the chosen set. The resolved set is mounted under its prefix and its URL feeds renderer.Options.Asset; a site with no set mounts no /assets/ route and remains fully usable.
- site/export.writeAssets keeps its theme-then-frontend copy order and now documents that it matches LoadAssets.
- Docs: asset reference (WithFallback, union, cache caveat), site engine (resolution precedence and register site-before-web order), site render, web provider binding, site-publish precedence, ADR-0027, CONTEXT Asset entry, and the site provider config comment.

Tests (black-box): asset WithFallback; sitecfg LoadAssets project-over-theme, theme-only, neither; site/provider shared binding (custom prefix + renderer URL + theme fallback), explicit-over-binding, theme-only, project-over-theme union, and no-assets (no /assets route, themed 404 still renders). Mutations in review confirmed the binding, union, loader-order and route assertions fail under the corresponding regressions.

Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (102 packages, 0 failures); just lint (fmt-check, man-check, golangci-lint) 0 issues; just docs-site and just example-site green; runtime serve on 127.0.0.1:18165 returned 200 for / , /assets/chroma.css (theme) and /assets/css/app.css (frontend).

Review: round 1 = 5/5 ACs PASS with 1 blocking stale-doc finding (asset.md still described an fs.FS merge), fixed plus strengthened provider tests. Round 2 = 5/5 ACs PASS with 1 blocking provider-ordering doc claim (web may register before site, which could let web Boot accept requests first), fixed to require web/provider after site/provider; that doc fix was verified by grep plus the full gates because the two-round review cap was reached.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added asset.Assets.WithFallback for layered sources (prefix/URLBase/cache/manifest preserved), made sitecfg.LoadAssets serve the project frontend over theme files, and taught site/provider to resolve the optional "assets" binding at Boot (explicit Assets wins, theme-only when neither exists) while always layering theme assets underneath. The static export's existing frontend-wins copy order is now documented as the same rule. Docs/reference, ADR-0027 and CONTEXT were updated.

Why: TASK-159 bound the app's built frontend as "assets", but site/provider still required an explicit set and the CLI loader served theme files first while the build copied the frontend last. Serve and build now agree, and a docs app composed from web/provider + site/provider works without duplicating asset wiring.

Verification: gofmt clean; go build; go vet; go test -race ./... (102 packages, 0 failures); just lint 0 issues; just docs-site and just example-site green; runtime serve returned theme and frontend assets plus the index. Tests cover explicit assets, shared binding, theme-only, frontend-over-theme and no-assets.

Risks: a wrong-typed or failing "assets" binding still degrades to theme-only (same soft-dependency policy as search/site.blocks); an Immutable set propagates its cache policy to unhashed theme fallbacks (documented); re-layering an already-unioned explicit set is harmless. Out of scope and untouched: TASK-164 (gen docs serve/watch, retiring the site CLI) and TASK-166 (make docs).
<!-- SECTION:FINAL_SUMMARY:END -->
