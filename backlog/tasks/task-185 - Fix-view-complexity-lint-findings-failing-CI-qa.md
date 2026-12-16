---
id: TASK-185
title: Fix view complexity lint findings failing CI qa
status: To Do
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:49:00Z'
labels:
  - ci
  - qa
  - lint
  - view
dependencies: []
ordinal: 185000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 49874839143 fails in the qa golangci-lint job on three view complexity findings: view/loader.go:163 (*Loader).Render (gocognit 36 > 23), view/scope.go:198 buildEngineScopes (gocognit 33 > 23), and view/scope.go:306 resolveEngineScopes (gocognit 49 > 23). These are real current CI blockers reported locally as well.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 view/loader.go Render and view/scope.go buildEngineScopes/resolveEngineScopes are refactored below the gocognit threshold without behavior changes.
- [ ] #2 Existing view/content/site tests remain green (race enabled); no behavior/API changes or test-only seams are introduced.
- [ ] #3 golangci-lint run ./view/... reports no findings; full just lint passes once TASK-186 fixes the independent site findings.
- [ ] #4 The CI qa job is green once TASK-185 and TASK-186 land.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
CI evidence: run 49874839143 qa job failed at view/loader.go:163 (gocognit 36), view/scope.go:198 (33), view/scope.go:306 (49).
<!-- SECTION:NOTES:END -->
