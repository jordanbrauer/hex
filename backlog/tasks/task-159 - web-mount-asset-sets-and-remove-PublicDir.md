---
id: TASK-159
title: 'web: mount asset sets and remove PublicDir'
status: To Do
assignee: []
created_date: '2026-12-11T20:02:00Z'
updated_date: '2026-12-11T20:02:00Z'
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
- [ ] #1 web/provider accepts/constructs an asset set, mounts it at its prefix and binds "assets" in the container.
- [ ] #2 PublicDir is removed from web/provider; web.Static remains for web/public and SPA fallback.
- [ ] #3 view/provider optionally resolves "assets" and supplies the asset template function without coupling hex/view to storage.
- [ ] #4 Provider ordering and bindings are documented; tests cover mount, binding and missing-asset behavior.
- [ ] #5 gofmt, vet, build, race tests, examples and docs are green.
<!-- AC:END -->
