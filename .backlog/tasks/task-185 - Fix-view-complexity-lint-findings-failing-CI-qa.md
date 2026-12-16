---
id: TASK-185
title: Fix view complexity lint findings failing CI qa
status: Done
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:52:00Z'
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
- [x] #1 view/loader.go Render and view/scope.go buildEngineScopes/resolveEngineScopes are refactored below the gocognit threshold without behavior changes.
- [x] #2 Existing view/content/site tests remain green (race enabled); no behavior/API changes or test-only seams are introduced.
- [x] #3 golangci-lint run ./view/... reports no findings; full just lint passes once TASK-186 fixes the independent site findings.
- [x] #4 The CI qa job is green once TASK-185 and TASK-186 land.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extract small helpers from (*Loader).Render in view/loader.go so each stage is a flat method call, preserving stage order and error text.
2. Split buildEngineScopes in view/scope.go into source-collection helpers (template vs markdown units) and keep fs.WalkDir error handling unchanged.
3. Split resolveEngineScopes in view/scope.go into helpers for node creation, branch construction, unit dispatch, and template inheritance.
4. Verify with gofmt, go vet, go test -race ./..., golangci-lint run ./view/..., and report full just lint status (TASK-186 site findings expected).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Refactored the three gocognit hotspots into focused unexported helpers with no exported API, test-only seam, or error-text changes. view/loader.go Render now delegates per-page stages to renderPageWithTransforms/applyArtifactTransforms/finishPage. view/scope.go splits buildEngineScopes into scopeSourceCollector helpers and resolveEngineScopes into node seeding, ordering, branch building, unit grouping, and template population helpers.

Evidence: gofmt -l . empty; go build ./... clean; go vet ./... clean; go test -race ./... all packages pass; golangci-lint run ./view/... reports 0 issues. Full just lint remains red only on TASK-186 site findings (site/hooks_build_test.go:633 funlen, site/build.go:260 gocognit, site/sitecfg/sitecfg_test.go:379 gocognit). AC #4 awaits TASK-186 landing and CI run; local preconditions for the qa view slice are green.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed view/loader.go and view/scope.go only: extracted small focused helpers to bring Render, buildEngineScopes, and resolveEngineScopes below the gocognit threshold while preserving behavior, public API, and error text.

Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./... all pass, golangci-lint run ./view/... 0 issues. just lint fails only on the independent site findings assigned to TASK-186.

Risk: low; pure structural refactor covered by existing view/content/site black-box tests. AC #4 confirmed when TASK-186 lands and CI qa runs.
<!-- SECTION:FINAL_SUMMARY:END -->
