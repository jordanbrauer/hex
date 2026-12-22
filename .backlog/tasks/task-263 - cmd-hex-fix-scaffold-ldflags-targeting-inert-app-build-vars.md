---
id: TASK-263
title: 'cmd/hex: fix scaffold ldflags targeting inert app/build vars'
status: Done
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T20:24:00Z'
labels:
  - cli
  - scaffolder
  - release
  - bug
milestone: m-25
dependencies: []
type: bug
ordinal: 263000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Feedback from the jobhunt build: init templates point `-X` ldflags at `{{.ModulePath}}/app/build.*` in justfile.tmpl and goreleaser.yaml.tmpl, but version/commit/branch/date are read from `github.com/jordanbrauer/hex/build.*`; `build.go.tmpl` only declares dead package vars and its comment documents the wrong target. Release metadata is silently inert (`dev`) until consumers patch their own scaffolding; docs currently carry a WARNING instead of fixing the template.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Scaffolded justfile and goreleaser ldflags inject version metadata into the variables actually read by hex/build (no inert app/build.* targets); a fresh scaffold's just build/release reports real version, commit, branch, and date rather than dev.
- [x] #2 Template build wrapper/comments are aligned or removed, docs warning reflects the fixed behavior, and scaffold tests assert generated ldflags targets match the build metadata consumers.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Fixed scaffold justfile/goreleaser ldflags to stamp github.com/jordanbrauer/hex/build version/commit/branch/date; removed inert app/build vars, updated comments/docs, aligned examples, added target and runtime metadata tests.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: scaffold ldflags/wrapper/docs/examples and tests now report real hex/build metadata. Why: TASK-263 release metadata fix. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check. Risks/follow-ups: goreleaser template mapping assertions are prefix-only; debug assertion weak but fields asserted.
<!-- SECTION:FINAL_SUMMARY:END -->
