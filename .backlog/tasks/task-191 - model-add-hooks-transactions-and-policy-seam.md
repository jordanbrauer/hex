---
id: TASK-191
title: 'model: add hooks, transactions, and policy seam'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - model
  - feature
milestone: m-14
dependencies:
  - TASK-190
ordinal: 191000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the model lifecycle pipeline: validation before transaction, write-action transactions by default (reads no transaction), before/after action and persistence hooks inside the transaction, after_commit/after_rollback outside it, per-action transactional opt-out, and the policy interface seam. Side effects belong after commit; use existing hex events/queue/utility helpers only at adapter boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Write actions run in a repository/transaction abstraction by default; read actions do not; custom actions can opt out (Transactional: false); multi-step actions can use explicit repository transactions.
- [ ] #2 Settled hook pipeline runs in order: validate -> begin tx -> before_create/before_update/before_destroy or before_action -> persistence -> after_create/before update/destroy or after_action -> commit -> after_commit/after_rollback.
- [ ] #3 Hooks inside transactions are documented/guarded as short/local (no external I/O); after_commit/after_rollback run outside the transaction and domain events/side effects can be deferred until after commit.
- [ ] #4 Policy hook interface is called at resource/action boundary with context and action metadata; no auth layer/principal implementation is invented (decision-24 remains separate).
- [ ] #5 Black-box tests use fake repositories/transactions to verify hook order, rollback/after_rollback, commit/after_commit, read vs write transactions, opt-out, and policy seam; core imports only allowed kernel/utility packages.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define transaction/repository capability seam and hook interfaces on actions/models. 2. Implement pipeline ordering around validation/persistence/commit. 3. Add after_commit/after_rollback/opt-out semantics and policy hook. 4. Add transaction/hook fixtures/tests with fake repo. 5. Update doc-13/ADR later; verify architecture.
<!-- SECTION:PLAN:END -->
