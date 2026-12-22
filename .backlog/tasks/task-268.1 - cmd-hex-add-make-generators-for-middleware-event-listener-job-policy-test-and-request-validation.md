---
id: TASK-268.1
title: >-
  cmd/hex: add make generators for middleware, event/listener, job, policy,
  test, and request validation
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - cmd/hex
documentation:
  - doc-18
parent_task_id: TASK-268
priority: medium
type: enhancement
ordinal: 282000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Extend hex make generator coverage across existing seams only: middleware, event/listener, job, policy, test, and request validation. Seeder/factory generation is tracked with the seeder/factory decision.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each listed generator scaffolds compilable code wired above the correct marker comments and has black-box generator tests.
- [ ] #2 Generated output, help text, manpages, and generator docs stay in sync under just check.
<!-- AC:END -->
