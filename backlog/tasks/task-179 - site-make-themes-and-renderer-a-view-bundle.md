---
id: TASK-179
title: 'site: make themes and renderer a view bundle'
status: Done
assignee: []
created_date: '2026-12-15T17:43:00Z'
updated_date: '2026-12-15T18:23:00Z'
labels:
  - site
  - view
  - feature
milestone: m-13
dependencies:
  - TASK-177
type: feature
ordinal: 179000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Unify site/render, site/provider and theme handling around one view engine construction path. The theme is a view bundle (templates/assets/tokens/funcs) over the merged overlay FS; asset func/prefix ownership and map-vs-struct render data are defined once. Do not add directory-scoped Lua scripts here (m-12 TASK-171+); keep this task compatible with their future integration.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/render and view/provider share one engine/option construction seam instead of hard-coded duplicate view.New extension/preprocessor setups; asset() and asset prefix have one owner and precedence rule.
- [x] #2 Theme templates/assets/tokens/funcs are consumed as a view template bundle over the merged overlay FS; page names (index, entry, section, tag, tags, lexicon, stats, search, notfound, 500, partials/search-results) and HasPage behavior remain compatible.
- [x] #3 The settled map-root/struct data rule is implemented or explicitly deferred with no hidden reflection; site theme view models remain field-compatible.
- [x] #4 Tests cover theme overlay, page dispatch, asset precedence, 404/500, search fragment and docs/examples themes.
- [x] #5 gofmt, vet, build, race tests, docs-site and example-site pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add view.Bundle/NewBundle as the single engine construction seam (extensions, preprocessors, funcs, asset injection, options) and route view/provider and site/render through it.
2. Adapt site/theme into a view bundle over the merged overlay FS; keep page dispatch and HasPage names.
3. Centralize asset prefix/URL precedence in hex/asset and site/sitecfg; wire site/provider, site/render, export and view/provider; remove render /assets/ fallback.
4. Switch site/render to explicit map roots mirroring view-model fields without reflection.
5. Add black-box tests for bundle seam, theme overlay, page dispatch/HasPage, asset precedence, 404/500, search fragment, and run docs/example site gates.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented view.Bundle/NewBundle as the single engine construction seam (extensions, preprocessors, funcs, injected asset func, consumer options); view/provider, site/theme.ViewBundle and site/render all build through it. Asset precedence/prefix ownership now lives in asset.ResolvePrefix/URLFunc and sitecfg.ResolveAssets/LoadAssets; site/provider and export consume it, site/render no longer hard-codes /assets/. site/render builds explicit map[string]any roots mirroring the exported view-model fields with no reflection, while view still passes any root through. Added black-box tests for bundle seam, overlay templates/tokens/funcs, page names/HasPage, search fragment, map roots, 404/500, asset precedence and prefix resolution, with fixtures under testdata/.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added view.Bundle/NewBundle; adapt site/theme into a view bundle over the merged overlay FS; route view/provider and site/render through the bundle seam; centralize asset prefix/URL precedence in hex/asset and sitecfg.ResolveAssets; remove site/render's hard-coded /assets/ fallback; pass explicit map roots from site/render while keeping view-model fields compatible.
Why: ADR-0028 makes view the one template/theme construction path and asset the one URL/prefix owner; themes become view bundles and render data is map-first for future m-12 scripts.
Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./...; just docs-site; just example-site (all passed; golangci-lint deferred to CI).
Risks: export/preview/config/hook parity and CLI wiring remain TASK-180; m-12 per-scope scripts are not added.
<!-- SECTION:FINAL_SUMMARY:END -->
