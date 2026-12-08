---
id: TASK-138
title: 'docs: reference — events, policy, telemetry, retry, rate limit'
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
ordinal: 138000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: events (sync/async, error reporting), policy (Casbin model/adapter, read-only Lua surface), telemetry (tracer/meter, log correlation, shutdown), retry and ratelimit. Include failure/backoff behavior and observability.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover all packages with API/config/failure semantics.
- [ ] #2 Runnable or verified examples for events/policy/retry.
- [ ] #3 Links to ADRs (0011,0014,0024/0026 where relevant) and guides; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->
