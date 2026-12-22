---
id: TASK-271.1
title: 'docs: reconcile parity reference, guides, manpages, stubs, and doc-18 matrix'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-270.1
references:
  - docs
  - docs/wiki
documentation:
  - doc-18
parent_task_id: TASK-271
priority: medium
type: docs
ordinal: 286000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Finalize parity documentation after slices land: update reference and guides for persistence/web/testing/generators/contracts, regenerate manpages and Teal stubs, and update the doc-18 capability matrix with evidence.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All parity reference/guides and generated manpages/Teal stubs match sources under just lint.
- [ ] #2 doc-18 matrix records final Done/Excluded status with fixture-app or black-box test evidence; no parity slice has stale docs.
<!-- AC:END -->
