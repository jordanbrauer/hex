---
id: TASK-2
title: Add tests for db/postgres
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T22:44:00Z'
labels:
  - bug
  - tests
milestone: m-0
dependencies: []
references:
  - db/postgres/postgres.go
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
db/postgres/postgres.go is implemented but has zero test coverage; db/sqlite has full migration tests against real testdata. Mirror that coverage for postgres (may need testcontainers or a dockerized fixture — see backlog/docs/doc-2 - Follow-ups-and-Ideas.md stance on testcontainers).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Integration tests live in db/postgres as //go:build integration files in package postgres_test; default gates (just test, race, check, CI unit matrix) neither compile nor run them; the qa CI job adds go vet -tags=integration ./... so tagged code stays compilable.
- [ ] #2 HEX_TEST_POSTGRES_DSN drives the suite (clean t.Skip when unset); each test creates a uniquely named database through the maintenance connection and drops it in t.Cleanup, so tests are t.Parallel-safe with no shared schema state.
- [ ] #3 All migrations/fixtures are real .sql files under db/postgres/testdata (valid up/down pairs plus a deliberately broken migration), embedded via //go:embed; no SQL appears as Go string literals.
- [ ] #4 Coverage: up applies and schema/schema_migrations version are asserted from the server catalogs; second Migrate is a no-op returning nil; MigrateDown and MigrateSteps move the version as documented; a missing directory surfaces the iofs error; a broken migration surfaces an error and the dirty version rather than being masked.
- [ ] #5 compose.yaml pins the postgres image with a healthcheck (port 5433), justfile gains postgres-up/postgres-down/test-integration (the last sets HEX_TEST_POSTGRES_DSN), and an ubuntu-only CI integration job uses the same pinned service image to run the same recipe; the existing unit matrix is unchanged.
- [ ] #6 Docs updated (AGENTS.md Building and testing, CONTRIBUTING.md) including the driver dependency note (lib/pq promoted or driver choice justified); gofmt clean, go vet (default and -tags=integration) clean, unit race suite green; integration evidence recorded in the ticket notes (real run, or explicitly compile+skip locally with CI as the first real run).
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design settled 2026-12-06 (owner discussion after decision-4): (1) separation = //go:build integration on *_integration_test.go + HEX_TEST_POSTGRES_DSN skip guard; qa job adds `go vet -tags=integration ./...` so tagged code cannot rot. (2) isolation = a fresh database per test created via the maintenance connection, dropped in t.Cleanup, t.Parallel-safe. (3) every fixture is a real .sql file under db/postgres/testdata, embedded with //go:embed — no SQL string literals in Go. Environment: no Docker/postgres on the author machine; real-run evidence requires the CI service, a compose run elsewhere, or a throwaway embedded-postgres harness in /tmp (never added to hex go.mod).
<!-- SECTION:NOTES:END -->
