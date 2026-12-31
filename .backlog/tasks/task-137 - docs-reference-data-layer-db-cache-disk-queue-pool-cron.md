---
id: TASK-137
title: 'docs: reference — data layer (db, cache, disk, queue, pool, cron)'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T13:35:00Z'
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
- [x] #1 Pages cover all packages with migrations/DSN/mount/retry semantics and config keys.
- [x] #2 Runnable examples or verified snippets for db and queue; disk mount/DSN examples current.
- [x] #3 Links to ADRs/guides and cross-links correct; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research: read db/cache/disk/queue/pool/cron sources, providers, ADRs 0004/0008/0009/0010, tests, compose.yaml.
2. Write reference/db.md: Open/Config/Tune, drivers, Migrate/MigrateDown/MigrateSteps, provider lifecycle, config keys, integration setup, errors/transactions.
3. Write reference/cache.md: interface, typed helpers, memory driver, provider/config, TTL semantics, Lua module.
4. Write reference/disk.md: Disk interface, local driver, provider/config, Mounts/DSN, URL/ErrNotSupported, Lua handles, Backend for S3/MinIO.
5. Write reference/queue.md: interface, memory/sqlite drivers, provider, publish/delay/consume/retry semantics.
6. Write reference/queue/jobs.md: Runner, Dispatch/Register, retries/backoff/DLQ, shutdown.
7. Write reference/pool.md and reference/cron.md.
8. Verify every Go snippet in a scratch module with replace; run just docs-site; check red links/search/graph.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented 2026-12-08. Seven reference pages under docs/wiki/content/reference/: db.md, cache.md, disk.md, queue.md, queue/jobs.md, pool.md, cron.md (2944 lines). Every signature, default, error string, lifecycle ordering and lifecycle claim re-checked against source, tests, justfile/compose/CI and ADRs 0004/0005/0008/0009/0010/0026.

Snippet verification: every Go program compiled and run from a scratch module (/tmp/hexsnippets) with replace github.com/jordanbrauer/hex => this checkout — db (Open+Migrate+Steps), dbtx, dbprovider, cache, disk (Mounts/DSN/errors), diskprovider, queue (memory), queuesqlite (durability), queueprovider, jobs (retry+DLQ), jobsprovider, pool (+fanOut), cron, cronprovider. Output matches every documented text block.

Corrections made after two independent review passes: (1) Message.DeliverAt is stamped with publish time, not zero, for immediate messages; (2) the Postgres migration driver leases one pooled connection per Migrate/MigrateDown/MigrateSteps and hex leaves the migrator unclosed because golang-migrate's Close also closes the caller's *sql.DB — documented, not fixed at the time (code change out of scope), later fixed by TASK-258 via sqldb.Conn + WithConnection and per-call Close, with the docs caveats removed; (3) scaffolded apps import config/provider unaliased, so the page no longer claims they carry configprovider; (4) SQLite rows are deleted on ack or when MaxRetries drops them, not only on handler success; (5) disk/provider distinguishes an unknown namespace error from a namespace with no [disks.*]; (6) jobs max_attempts is omitted unless a per-dispatch override sets it. Nits fixed: cache Remember error semantics, pool queue-size-0 semantics and helper list, disk Configs() guidance, db BeforeMigrate gating and fixture dialect note, queue nil-handler errors and shutdown-deadline wording.

Evidence: just docs-site green (28 entries, 108 links, 0 red links); all seven routes present in dist/wiki, reference/index.html, search-index.json and graph.json; gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... (100 packages ok), golangci-lint 0 issues, just lua-check and just man-check clean. No production code touched.

Out of scope / follow-up: pre-existing stale Go doc comments (disk/disk.go path rules and Writer truncation timing, cron/cron.go's non-existent WithRobfigOption, cron/provider's orphaned ShutdownTimeout comment) deserve a separate docs-sync ticket.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the data-layer reference batch (db, cache, disk, queue, queue/jobs, pool, cron): seven pages covering purpose/when, API, config keys, lifecycle and ownership, concurrency, runnable examples, failure modes and GoDoc/ADR/test links. Every Go snippet was run from a scratch module that replaces hex with this checkout, and two independent reviews caught and fixed factual errors — most notably the Postgres migration connection lease, immediate-message DeliverAt stamping, scaffold provider aliasing, and SQLite delete-on-exhaustion. Verification: just docs-site (28 entries, 108 links, 0 red links, all pages in the reference index/search/graph), gofmt clean, go build, go vet, go test -race -count=1 (100 packages), golangci-lint 0 issues, just lua-check, just man-check. Risks: the Postgres migration lease is documented rather than fixed, and stale Go doc comments in disk/cron are left for a follow-up docs-sync ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
