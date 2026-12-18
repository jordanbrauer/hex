---
id: TASK-225
title: 'session: core manager, file/sql stores, and provider config'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:47:00Z'
labels:
  - session
  - security
  - infra
milestone: m-20
dependencies: []
ordinal: 225000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/session infrastructure per ADR-0037/doc-16: transport-free session manager/store interfaces with server-side opaque random session IDs, expiry/GC, rotation/regeneration, values and bounded size; file driver for local/demo (secure perms/data dir), SQL driver over hex/db with generated/explicit sessions table migration; provider config/lifecycle selects SQL when database configured, file otherwise; no shipped memory driver—tests use file driver in t.TempDir() or a test-local Store; no Echo/web imports in core. Reuse hex/id, hex/db, hex/config/provider; no auth/web/CSRF yet. Add tests for lifecycle/rotation/expiry/concurrency/corrupt data/store selection/migrations/file permissions and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/session core provides session IDs/values/Store/Session manager with opaque crypto-random IDs, expiry, rotation/regenerate, bounded data and cleanup semantics; core has no transport/web/auth/provider imports.
- [ ] #2 file and SQL drivers implement the same store contract; file driver uses secure permissions/GC, SQL driver uses hex/db with raw SQL sessions migration/table and expiry cleanup; no shipped memory driver is required.
- [ ] #3 session/provider selects DB-backed storage when a database is configured and file storage for local/demo without DB, following Register/Boot/Shutdown with no I/O/Make in Register; tests use temp-dir file store or a test-local Store.
- [ ] #4 Black-box tests cover store contract parity, lifecycle/expiry/rotate/concurrency/corrupt values/SQL integration/file permissions/provider selection; package docs/reference updated; no new dependencies.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design hex/session core/store/manager API and migration/table contract. 2. Implement file/sql drivers + tests (no shipped memory driver; tests use temp-dir file/test-local store). 3. Add session/provider config/selection/lifecycle and docs. 4. Run gates/review/commit.
<!-- SECTION:PLAN:END -->
