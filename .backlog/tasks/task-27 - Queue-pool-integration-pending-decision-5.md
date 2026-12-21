---
id: TASK-27
title: 'Queue-pool integration: bounded job concurrency via WithConcurrency(n)'
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
  - queue
milestone: m-1
dependencies: []
references:
  - >-
    .backlog/decisions/decision-5 -
    Queue-pool-integration-wire-queue-consumers-to-bounded-pools-ADR-0010-open-consequence.md
ordinal: 27000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement decision-5 option 1: first-class bounded concurrency via jobs.WithConcurrency(n) backed by hex/pool. Runner.Start creates a pool when n > 1; the queue callback submits the job and waits so ack/retry/backoff/DLQ semantics are unchanged; default remains 1; Stop drains in-flight tasks; pool-full backpressure replaces unbounded goroutines. queue/jobs → pool only (pool never imports queue).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 jobs.WithConcurrency(n) starts a hex/pool-backed bounded pool when n > 1; default remains serial (1).
- [ ] #2 Bound is never exceeded under concurrent handlers; retry/backoff/DLQ behaviour is unchanged; full pool backpressures instead of dropping messages.
- [ ] #3 Runner owns the pool lifecycle (create at Start, release at Stop); Stop drains in-flight tasks before closing the subscription.
- [ ] #4 Tests cover bound, default-serial, retry/DLQ unchanged, Stop drain, and backpressure; docs updated.
- [ ] #5 ADR-0010 consequence amended (no new ADR; decision-5 resolves the open consequence); queue/jobs → pool dependency direction asserted by tests/arch.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: cleared stale 'pending decision-5' blocker — decision-5 accepted 2026-12-04; retitled and ACs copied from its Consequences.
<!-- SECTION:NOTES:END -->
