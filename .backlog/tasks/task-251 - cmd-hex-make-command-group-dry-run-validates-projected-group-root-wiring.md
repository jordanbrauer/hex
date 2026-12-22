---
id: TASK-251
title: 'cmd/hex: make command --group --dry-run validates projected group-root wiring'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T21:51:00Z'
labels:
  - cli
  - generators
milestone: m-25
dependencies: []
type: bug
ordinal: 251000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
cmd/hex/app/command/make/command/group.go renders the group root (no-op under --dry-run) then WireMarker reads the uncreated file, so the first command in a new group cannot be previewed with --dry-run (documented in docs/wiki/content/reference/cli/make.md:400). TASK-12 left this as an untracked follow-up.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 make command --group <new> --dry-run reports the projected group-root render + wiring actions without failing.
- [x] #2 Regression test in cmd/hex/app/command/make/command_test.go; make.md warning removed.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added in-memory RenderTemplate/WireMarkerSource for projected dry-run wiring; group dry-run now previews new group root and wiring, tests + make.md warning removed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: generator service projected render/wire helpers, command group dry-run path, regression tests, make.md. Verification: gofmt, go build, go vet, go test -race, just check, git diff --check, reviewer AC pass.
<!-- SECTION:FINAL_SUMMARY:END -->
