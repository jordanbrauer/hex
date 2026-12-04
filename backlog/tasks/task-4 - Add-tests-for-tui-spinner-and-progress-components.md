---
id: TASK-4
title: Add tests for tui spinner and progress components
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T22:32:00Z'
labels:
  - tests
milestone: m-0
dependencies: []
references:
  - tui/components/
ordinal: 4000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
tui/components/spinner/ and tui/components/progress/ have no test files; every other tui component (repl, console, renderer, markup) is tested.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
REWORK per black-box test convention: all tests now package <pkg>_test against exported API only. Removed the unexported run() seam (test hack) — replaced with public WithProgramOptions(tea.ProgramOption...) option, a real feature for embedding/headless use. Removed disk/provider's test-oriented Disk() method (was unused). Convention recorded in AGENTS.md (Test packages and boundaries) + add-hex-package skill.
<!-- SECTION:NOTES:END -->
