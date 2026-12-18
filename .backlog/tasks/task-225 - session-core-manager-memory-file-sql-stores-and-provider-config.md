---
id: TASK-225
title: 'session: core manager, memory/file/sql stores, and provider config'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:38:00Z'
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
Build hex/session infrastructure per ADR-0037/doc-16: transport-free session manager/store interfaces with server-side opaque random session IDs, expiry/GC, rotation/regeneration, values and bounded size; memory driver for tests, file driver for local/demo (secure perms/data dir), SQL driver over hex/db with generated/explicit sessions table migration; provider config/lifecycle selects SQL when database configured, file otherwise, memory in tests; no Echo/web imports in core. Reuse hex/id, hex/db, hex/config/provider; no auth/web/CSRF yet. Add tests for lifecycle/rotation/expiry/concurrency/corrupt data/store selection/migrations and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/session core provides session IDs/values/Store/Session manager with opaque crypto-random IDs, expiry, rotation/regenerate, bounded data and cleanup semantics; core has no transport/web/auth/provider imports.
- [ ] #2 memory, file, and SQL drivers implement the same store contract; file driver uses secure permissions/GC, SQL driver uses hex/db with raw SQL sessions migration/table and expiry cleanup.
- [ ] #3 session/provider selects DB-backed storage when a database is configured, file storage for local/demo without DB, and memory for tests, following Register/Boot/Shutdown with no I/O/Make in Register.
- [ ] #4 Black-box tests cover store contract parity, lifecycle/expiry/rotate/concurrency/corrupt values/SQL integration/file permissions/provider selection; package docs/reference updated; no new dependencies.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design hex/session core/store/manager API and migration/table contract. 2. Implement memory/file/sql drivers + tests. 3. Add session/provider config/selection/lifecycle and docs. 4. Run gates/review/commit.
<!-- SECTION:PLAN:END -->
