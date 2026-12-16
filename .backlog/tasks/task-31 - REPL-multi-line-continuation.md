---
id: TASK-31
title: 'REPL: multi-line continuation'
status: Done
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-06T19:21:00Z'
labels:
  - feature
  - repl
milestone: m-1
dependencies: []
references:
  - docs/wiki/content/repl.md
ordinal: 31000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
docs/wiki/content/repl.md limitation (was tracked externally as pi-fox.6): function definitions must be one-liners; detect incomplete input and continue reading.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-06: already implemented in d148f83 (multi-line input continuation in tui/components/repl and lua/repl); the stale limitation bullet was removed from docs/wiki/content/repl.md. Closed as already-implemented.
<!-- SECTION:NOTES:END -->
