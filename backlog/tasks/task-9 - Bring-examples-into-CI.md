---
id: TASK-9
title: Bring examples/* into CI
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:24:00Z'
labels:
  - ci
milestone: m-0
dependencies: []
references:
  - examples/
ordinal: 9000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
examples/swapi and bare-hex-app each have their own go.mod (ai-lua lives in the root module); examples/wiki is a node/Vite project and are not built by root CI — silent drift risk (bare-hex-app already needed a go.mod fix in ef27a1a). Add a CI job that builds/tests them, or adopt a go.work workspace.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A `just examples` recipe discovers every nested module automatically (globs directories containing go.mod; no hand-maintained list) and runs go build, go vet and go test in each.
- [ ] #2 `just examples` is folded into `just check`, so the local gate covers examples.
- [ ] #3 CI runs the same recipe (single job), so local and CI cannot disagree about examples.
- [ ] #4 examples/wiki (Node) is explicitly out of scope and covered by the frontend/site CI ticket; examples/ai-lua stays covered by the root module.
- [ ] #5 Contributor docs (justfile comment and/or CONTRIBUTING) mention the recipe and what it covers.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-2 resolved 2026-12-06 (option 2): `just examples` recipe over nested go.mod dirs, folded into `just check`; one CI job runs the same recipe; no go.work.
<!-- SECTION:NOTES:END -->
