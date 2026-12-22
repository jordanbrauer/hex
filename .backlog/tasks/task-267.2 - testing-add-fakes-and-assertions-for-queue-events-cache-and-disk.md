---
id: TASK-267.2
title: 'testing: add fakes and assertions for queue, events, cache, and disk'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - hextest
  - queue
  - events
  - cache
  - disk
documentation:
  - doc-18
parent_task_id: TASK-267
priority: medium
type: feature
ordinal: 281000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Provide test fakes/assertion helpers for existing queue, events, cache, and disk seams where behavior cannot be asserted through current helpers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Typical action and service tests can assert emitted events, queued jobs, cache state, and disk/filesystem effects through documented helpers.
- [ ] #2 Black-box tests cover each fake/assertion helper; docs and reference pages updated.
<!-- AC:END -->
