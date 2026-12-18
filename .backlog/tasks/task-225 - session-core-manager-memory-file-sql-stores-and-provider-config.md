---
id: TASK-225
title: 'session: core manager, file/sql stores, and provider config'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T23:25:00Z'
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
- [x] #1 hex/session core provides session IDs/values/Store/Session manager with opaque crypto-random IDs, expiry, rotation/regenerate, bounded data and cleanup semantics; core has no transport/web/auth/provider imports.
- [x] #2 file and SQL drivers implement the same store contract; file driver uses secure permissions/GC, SQL driver uses hex/db with raw SQL sessions migration/table and expiry cleanup; no shipped memory driver is required.
- [x] #3 session/provider selects DB-backed storage when a database is configured and file storage for local/demo without DB, following Register/Boot/Shutdown with no I/O/Make in Register; tests use temp-dir file store or a test-local Store.
- [x] #4 Black-box tests cover store contract parity, lifecycle/expiry/rotate/concurrency/corrupt values/SQL integration/file permissions/provider selection; package docs/reference updated; no new dependencies.
- [x] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement hex/session core (IDs, Record/Store contract, test-local store tests, Session/Manager lifecycle, expiry/rotation/bounds/concurrency, CookieConfig, architecture test).
2. Implement hex/session/file store (hash filenames, 0700/0600 perms, atomic create/save, corrupt/symlink/size handling, GC) with black-box tests.
3. Implement hex/session/sql store (dialect-aware SQLite/Postgres queries, hashed IDs, embedded raw SQL migrations, GC) with SQLite integration/concurrency/corrupt tests.
4. Add hex/session/provider (embedded config/session.toml + cue, env/config precedence, auto SQL-else-file selection, lifecycle/GC goroutine, bindings) and black-box tests.
5. Update docs/wiki reference+guide, README/doc-1/CONTEXT, run gates, independent review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/session core (256-bit crypto/rand base64url IDs, Record/Store contract, Session/Manager with create/load/save/destroy/regenerate/GC, absolute+idle expiry, JSON value bounds, concurrency-safe values, canonical errors, shared CookieConfig defaults), hex/session/file (hashed filenames, 0700/0600 perms, temp+link/rename atomic writes, O_NOFOLLOW/symlink+size checks, GC), hex/session/sql (hex/db *sql.DB, SHA-256 id_hash at rest, SQLite/Postgres placeholders, embedded raw migrations via MigrationSQL/Migrate, GC), and hex/session/provider (embedded session.toml+cue, HEX_SESSION_* > config store precedence, auto SQL when database configured else file, lazy Register, Boot store/manager+GC, Shutdown stop/cleanup, session/store/config bindings). Added black-box tests, embedded fixtures, docs/wiki reference+guide, README/CONTEXT/doc-1/AGENTS updates; no memory driver, no HTTP/CSRF/auth scope, no new module dependencies. Independent review round 2: 5/5 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/session core, file and SQL stores, session provider, tests/fixtures, and docs/wiki reference+guide plus package registry docs. Why: ADR-0037 session foundation for server-side sessions without transport or auth coupling, with DB-backed storage when configured and secure local file storage otherwise. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., architecture tests, golangci-lint 0 issues, just lua-check/man-check/docs-site. Risks/limits: SQL Postgres runtime path covered by embedded migration/dialect logic while integration tests run SQLite; provider persists LastSeen touches with documented last-write-wins semantics; HTTP cookie/CSRF middleware remains TASK-226.
<!-- SECTION:FINAL_SUMMARY:END -->
