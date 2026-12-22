---
id: TASK-255
title: 'lua: drift gate fails on tracked *.d.tl stubs with no catalogue Target'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T22:00:00Z'
labels:
  - lua
  - ci
milestone: m-25
dependencies: []
type: chore
ordinal: 255000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
just lua-check only diffs git status after regeneration, so an orphan tracked *.d.tl stub whose module left gen/framework/catalog.go stays clean (TASK-118 risk note).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 lua-check/completeness gate fails when a tracked *.d.tl file has no catalogue Target.
- [x] #2 A test or scripted check proves the failure path; existing stubs pass.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added OrphanStubs + luacheck command, wired into just lua-check and CI docs job; black-box tests cover orphan failure and clean catalogue.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: framework orphan-stub checker, luacheck cmd, justfile/CI gate, tests/fixtures, docs. Verification: gofmt, go build, go vet, go test -race, just lua-check, just lint, just check, git diff --check, reviewer AC pass.
<!-- SECTION:FINAL_SUMMARY:END -->
