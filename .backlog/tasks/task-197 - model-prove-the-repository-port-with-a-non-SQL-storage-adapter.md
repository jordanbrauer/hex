---
id: TASK-197
title: 'model: prove the repository port with a non-SQL storage adapter'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - model
  - experiment
  - icebox
milestone: m-24
dependencies:
  - TASK-195
ordinal: 197000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up experiment after the model vertical slice: implement a non-SQL storage adapter (in-memory or other backend) against the same repository port to validate storage-agnostic model usage and identify migration/connection assumptions. Raw SQL migrations remain a SQL-adapter concern; multiple backend/connection selection is a design follow-up, not part of this experiment unless settled.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A non-SQL adapter implements the example model repository port and passes the shared model/action tests without SQL imports in domain/model core.
- [ ] #2 Document which behavior is storage-agnostic vs SQL-only (migrations, transactions, query/filtering, relations) and record any provider/connection-selection follow-up needed.
- [ ] #3 The experiment does not add runtime migration/model reflection or change the repository port contract unexpectedly; SQL example remains green.
- [ ] #4 Findings are recorded in a design doc/ticket note for future multiple-backend/connection work; no production dependency is added without an accepted decision.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Choose a minimal non-SQL adapter and implement the example repository port. 2. Run shared action/validation/hook tests against it. 3. Document storage/migration/connection gaps and next design questions. 4. Verify SQL example and gates remain green.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Owner decision 2026-12-17: non-SQL storage adapter experiment is future/icebox backlog only, not part of m-14 execution.
<!-- SECTION:NOTES:END -->
