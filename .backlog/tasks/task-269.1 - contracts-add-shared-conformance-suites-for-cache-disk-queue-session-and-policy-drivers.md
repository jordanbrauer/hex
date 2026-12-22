---
id: TASK-269.1
title: >-
  contracts: add shared conformance suites for cache, disk, queue, session, and
  policy drivers
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - cache
  - disk
  - queue
  - session
  - policy
documentation:
  - doc-18
parent_task_id: TASK-269
priority: medium
type: feature
ordinal: 284000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Create shared driver conformance suites for existing cache, disk, queue, session, and policy interfaces and run them against embedded drivers so future external drivers are cheap to validate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each named seam has a documented shared contract suite exercised by its embedded/in-process drivers.
- [ ] #2 Contract tests cover core semantics, error cases, and cleanup; just check passes and driver author docs explain how to run the suite.
<!-- AC:END -->
