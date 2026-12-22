---
id: TASK-251
title: 'cmd/hex: make command --group --dry-run validates projected group-root wiring'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T02:51:00Z'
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
- [ ] #1 make command --group <new> --dry-run reports the projected group-root render + wiring actions without failing.
- [ ] #2 Regression test in cmd/hex/app/command/make/command_test.go; make.md warning removed.
<!-- AC:END -->
