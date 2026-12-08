---
id: TASK-137
title: 'docs: reference — data layer (db, cache, disk, queue, pool, cron)'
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
ordinal: 137000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: db (Open/config/migrations, sqlite/postgres, integration test setup), cache (memory/shared semantics), disk (drivers, mounts, DSNs), queue/jobs (topics, retries, DLQ), pool and cron. Document lifecycle ownership, config keys, concurrency and test fixtures.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Pages cover all packages with migrations/DSN/mount/retry semantics and config keys.
- [ ] #2 Runnable examples or verified snippets for db and queue; disk mount/DSN examples current.
- [ ] #3 Links to ADRs/guides and cross-links correct; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->
