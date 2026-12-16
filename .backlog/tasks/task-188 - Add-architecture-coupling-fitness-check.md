---
id: TASK-188
title: Add architecture coupling fitness check
status: Done
assignee: []
created_date: '2026-12-16T21:11:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - architecture
  - ci
  - tooling
dependencies: []
ordinal: 188000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement doc-12's package boundary rules and coupling baseline as an automated root-level architecture test, add a just arch report recipe, record intentional exceptions, and update doc-12 with implementation status.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Root architecture_test.go enforces doc-12 package boundary rules from go list data with explicit provider/profile/testing/Lua-adapter exemptions and justified exceptions.
- [x] #2 just arch prints internal fan-in/fan-out coupling metrics and passes; go test ./... includes the gate.
- [x] #3 doc-12 records implementation status and baseline exceptions.
- [x] #4 gofmt, go vet, race tests, examples and lint pass.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added root architecture_test.go (role/import-direction rules + baseline metrics), just arch recipe, doc-12 implementation status, and explicit lua/repl TUI exception.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Implemented the architecture coupling baseline gate and report recipe, documented in doc-12.
<!-- SECTION:FINAL_SUMMARY:END -->
