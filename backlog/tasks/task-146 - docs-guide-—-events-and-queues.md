---
id: TASK-146
title: 'docs: guide — events and queues'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 146000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for async work: define events, subscribers, Emit/EmitAsync error behavior, queue publish/consume, jobs runner retries/backoff/DLQ, bounded concurrency, and testing. Link to events/queue reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Guide has runnable/verified examples for an event and a queued job, including retry/failure behavior.
- [ ] #2 Explains lifecycle/shutdown and testing strategy.
- [ ] #3 Links/style/build/search correct.
- [ ] #4 Independent reviewer verifies claims.
<!-- AC:END -->
