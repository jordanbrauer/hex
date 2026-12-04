---
id: TASK-6
title: Revisit container goroutine-ID cycle detection
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:06:00Z'
labels:
  - tech-debt
milestone: m-0
dependencies: []
references:
  - container/goid.go
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
container detects resolution cycles by parsing runtime.Stack for goroutine IDs on every Make — documented as intentional but hacky and slow. Evaluate alternatives (context-carried resolution chain, or making cycle detection opt-in for tests).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Pending decision-3 (keep vs context-carried vs opt-in).
<!-- SECTION:NOTES:END -->
