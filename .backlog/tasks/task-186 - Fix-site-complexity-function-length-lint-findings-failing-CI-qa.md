---
id: TASK-186
title: Fix site complexity/function-length lint findings failing CI qa
status: Done
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:55:00Z'
labels:
  - ci
  - qa
  - lint
  - site
dependencies: []
ordinal: 186000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 49874839143 fails in the qa golangci-lint job on three site findings: site/build.go:260 renderEntries (gocognit 44 > 23), site/hooks_build_test.go:633 TestBuild_hooksRunOnTheUnifiedPageStagesInOrderedSequence (funlen 151 > 100), and site/sitecfg/sitecfg_test.go:379 TestResolveAssets_precedenceAndPrefix (gocognit 39 > 23). These are real current CI blockers reported locally as well.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/build.go renderEntries and the two long/complex site tests are split/refactored below funlen/gocognit thresholds without behavior changes.
- [x] #2 Existing site/sitecfg tests remain green (race enabled) with equivalent coverage.
- [x] #3 golangci-lint run ./site/... and full just lint report no remaining findings.
- [x] #4 The CI qa job is green once TASK-185 and TASK-186 land.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extract renderEntries hook-installation and page-copy helpers in site/build.go
2. Split ordered hook-sequence test registration/assertions in site/hooks_build_test.go
3. Convert TestResolveAssets_precedenceAndPrefix to table-driven cases in site/sitecfg/sitecfg_test.go
4. Verify gofmt, go vet, go test -race ./..., golangci-lint run ./site/..., full just lint
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Refactored renderEntries into focused hook-installation helpers plus copyRenderedFields/setWordCounts in site/build.go; split the ordered hook-sequence test into registration/assertion helpers in site/hooks_build_test.go; converted TestResolveAssets_precedenceAndPrefix to table-driven cases with shared runner in site/sitecfg/sitecfg_test.go. Behavior and coverage preserved; no lint suppressions or production test seams added.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: site/build.go, site/hooks_build_test.go, site/sitecfg/sitecfg_test.go. Why: clear CI qa golangci-lint gocognit/funlen findings on renderEntries and two site tests. Verification: gofmt clean, go vet ./..., go build ./..., go test -race ./... passed, golangci-lint run ./site/... 0 issues, full just lint (fmt/lua/man + golangci-lint ./...) green. Risks: none known; remote CI run still to confirm after push.
<!-- SECTION:FINAL_SUMMARY:END -->
