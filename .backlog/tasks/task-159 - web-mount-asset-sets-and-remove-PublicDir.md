---
id: TASK-159
title: 'web: mount asset sets and remove PublicDir'
status: Done
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:27:00Z'
labels:
  - web
  - frontend
milestone: m-11
dependencies:
  - TASK-158
type: feature
ordinal: 159000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Make web/provider the owner of HTTP asset mounting. It should accept the configured asset set, mount it under /assets, bind "assets", and stop owning PublicDir. view/provider should optionally resolve the binding for asset() while web.Static remains the hand-authored public/SPA path.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 web/provider accepts/constructs an asset set, mounts it at its prefix and binds "assets" in the container.
- [x] #2 PublicDir is removed from web/provider; web.Static remains for web/public and SPA fallback.
- [x] #3 view/provider optionally resolves "assets" and supplies the asset template function without coupling hex/view to storage.
- [x] #4 Provider ordering and bindings are documented; tests cover mount, binding and missing-asset behavior.
- [x] #5 gofmt, vet, build, race tests, examples and docs are green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Replace web/provider PublicDir with an asset set (explicit Assets or AssetsFrom construction), mount the handler at Assets.Prefix(), and bind "assets".
2. Resolve the optional "assets" binding in view/provider and inject the standard asset template func; merge view.WithFuncs maps so app funcs do not clobber it.
3. Add black-box web/provider tests (mount, binding, missing assets, constructor errors) and view/provider tests (with/without assets, func merge).
4. Update in-repo call sites (examples/swapi, scaffolder template bridge) and reference/guide docs for provider ordering and bindings.
5. Verify gofmt, vet, build, go test -race ./..., just examples, just docs-site, just lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented: web/provider accepts an explicit *asset.Assets (Assets) or constructs one during Register from a container-resolved source (AssetsFrom; explicit Assets wins), mounts GET/HEAD under Assets.Prefix() and binds the set as "assets". PublicDir is removed; web.Static keeps hand-authored files and the SPA fallback. view/provider optionally resolves "assets" and injects the standard asset template func through Assets.URL; view.WithFuncs now accumulates so consumer funcs do not clobber it, and hex/view imports no asset/web package. In-repo call sites: examples/swapi and the init web-provider template bridge public/ to web.Static — the dist/web + /assets layout migration stays in TASK-160. Docs: reference/web|view|asset, the build-your-first-web-app guide, CONTEXT Asset entry, new ADR-0027, and an ADR-0018 superseded-in-part banner. Tests: web/provider covers custom prefix mount, HEAD, prefix/missing 404, binding identity, AssetsFrom construction, explicit-wins, (nil,nil), construction error, and no-assets Static/SPA; view/provider covers injection, func merge, consumer override, no-binding render, and the parse error when asset() has no binding. Evidence: gofmt clean, go build, go vet, go test -race ./... (102 packages ok, 0 FAIL), just examples, just docs-site, just lint (0 issues); a generated --web --frontend ts scaffold builds and vets. Review: round 1 5/5 ACs, 0 blocking; round 2 5/5 ACs with one doc-only blocking finding (a stale Boot-registration sentence in the web/provider package doc) fixed exactly as directed, then all gates re-run green. The review cap of two rounds was reached, so the doc fix was verified by grep plus gates rather than a third review.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: web/provider now owns built-asset mounting — it accepts *asset.Assets or a container-resolving AssetsFrom factory, mounts GET/HEAD under the set's prefix, binds "assets", and no longer has PublicDir. view/provider optionally injects asset() from that binding without coupling hex/view to storage; view.WithFuncs accumulates. swapi and the init template use web.Static for public/. Why: built frontend output needs one owner and one URL contract (/assets via hex/asset) instead of the overlapping PublicDir/Static/asset paths. Verification: gofmt, go build, go vet, go test -race ./... (102 ok), just examples, just docs-site, just lint 0 issues, generated scaffold build/vet. Risks: PublicDir removal is a breaking provider API change (pre-1.0); the scaffold still builds to public/ until TASK-160; AssetsFrom may read a bundler manifest during Register, documented as a deliberate exception.
<!-- SECTION:FINAL_SUMMARY:END -->
