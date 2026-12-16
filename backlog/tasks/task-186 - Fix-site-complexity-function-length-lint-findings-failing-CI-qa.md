---
id: TASK-186
title: Fix site complexity/function-length lint findings failing CI qa
status: To Do
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:49:00Z'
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
- [ ] #1 site/build.go renderEntries and the two long/complex site tests are split/refactored below funlen/gocognit thresholds without behavior changes.
- [ ] #2 Existing site/sitecfg tests remain green (race enabled) with equivalent coverage.
- [ ] #3 golangci-lint run ./site/... and full just lint report no remaining findings.
- [ ] #4 The CI qa job is green once TASK-185 and TASK-186 land.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
CI evidence: run 49874839143 qa job failed at site/build.go:260 (gocognit 44), site/hooks_build_test.go:633 (funlen 151), site/sitecfg/sitecfg_test.go:379 (gocognit 39).
<!-- SECTION:NOTES:END -->
