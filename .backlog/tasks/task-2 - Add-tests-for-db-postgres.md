---
id: TASK-2
title: Add tests for db/postgres
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T22:51:00Z'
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
db/postgres/postgres.go is implemented but has zero test coverage; db/sqlite has full migration tests against real testdata. Mirror that coverage for postgres (may need testcontainers or a dockerized fixture — see .backlog/docs/doc-2 - Follow-ups-and-Ideas.md stance on testcontainers).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Integration tests live in db/postgres as //go:build integration files in package postgres_test; default gates (just test, race, check, CI unit matrix) neither compile nor run them; the qa CI job adds go vet -tags=integration ./... so tagged code stays compilable.
- [x] #2 HEX_TEST_POSTGRES_DSN drives the suite (clean t.Skip when unset); each test creates a uniquely named database through the maintenance connection and drops it in t.Cleanup, so tests are t.Parallel-safe with no shared schema state.
- [x] #3 All migrations/fixtures are real .sql files under db/postgres/testdata (valid up/down pairs plus a deliberately broken migration), embedded via //go:embed; no SQL appears as Go string literals.
- [x] #4 Coverage: up applies and schema/schema_migrations version are asserted from the server catalogs; second Migrate is a no-op returning nil; MigrateDown and MigrateSteps move the version as documented; a missing directory surfaces the iofs error; a broken migration surfaces an error and the dirty version rather than being masked.
- [x] #5 compose.yaml pins the postgres image with a healthcheck (port 5433), justfile gains postgres-up/postgres-down/test-integration (the last sets HEX_TEST_POSTGRES_DSN), and an ubuntu-only CI integration job uses the same pinned service image to run the same recipe; the existing unit matrix is unchanged.
- [x] #6 Docs updated (AGENTS.md Building and testing, CONTRIBUTING.md) including the driver dependency note (lib/pq promoted or driver choice justified); gofmt clean, go vet (default and -tags=integration) clean, unit race suite green; integration evidence recorded in the ticket notes (real run, or explicitly compile+skip locally with CI as the first real run).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add db/postgres/testdata fixtures: valid 001/002 up+down pairs, a deliberately broken migration pair, and embedded read-only query files (no SQL literals in Go).
2. Add db/postgres/migrate_integration_test.go (//go:build integration, package postgres_test): HEX_TEST_POSTGRES_DSN gate, per-test unique database created/dropped via the maintenance connection, t.Parallel-safe, assertions for up/idempotent/down/steps/missing-dir/broken-migration+dirty version.
3. Add compose.yaml (pinned postgres:17-alpine, healthcheck, 5433) and justfile recipes postgres-up/postgres-down/test-integration.
4. Add ubuntu-only CI integration job with the same pinned service image running just test-integration; add go vet -tags=integration ./... to the qa job.
5. Update AGENTS.md + CONTRIBUTING.md testing sections (suite, DSN, recipes, CI job, lib/pq direct-dependency note).
6. Verify: gofmt, go vet (both tags), go test -race ./..., integration suite against a throwaway embedded-postgres server in /tmp; then review and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design settled 2026-12-06 (owner discussion after decision-4): (1) separation = //go:build integration on *_integration_test.go + HEX_TEST_POSTGRES_DSN skip guard; qa job adds `go vet -tags=integration ./...` so tagged code cannot rot. (2) isolation = a fresh database per test created via the maintenance connection, dropped in t.Cleanup, t.Parallel-safe. (3) every fixture is a real .sql file under db/postgres/testdata, embedded with //go:embed — no SQL string literals in Go. Environment: no Docker/postgres on the author machine; real-run evidence requires the CI service, a compose run elsewhere, or a throwaway embedded-postgres harness in /tmp (never added to hex go.mod).

Implemented 2026-12-06.

Design as settled: `db/postgres/migrate_integration_test.go` carries `//go:build integration` and `package postgres_test`; it embeds `testdata` with `//go:embed`. `HEX_TEST_POSTGRES_DSN` (URL form, e.g. `postgres://postgres:postgres@127.0.0.1:5433/postgres?sslmode=disable`) gates the suite with a clean `t.Skip`; the role needs `CREATE DATABASE`. Each test calls `testDatabase`, which creates `hex_test_<random>` through a separate maintenance pool and registers `t.Cleanup` in the order pool close -> drop (LIFO), terminating leftover backends and retrying the drop because golang-migrate leases a connection from the pool and never returns it. Every fixture, including the catalog/DDL statements, is a real .sql file under `db/postgres/testdata/` (migrations/, broken/, queries/); the Go test contains no SQL literals.

Decisions recorded:
- `github.com/lib/pq` was promoted from indirect to direct in go.mod because the integration test imports it (driver registration plus `pq.QuoteIdentifier`). Justified: it was already in the module graph as the driver golang-migrate's Postgres package uses, and it is imported only from the tagged test. Documented in AGENTS.md and CONTRIBUTING.md.
- decision-4 names `just postgres-test`; ticket/AC names `just test-integration`. The justfile keeps `alias postgres-test := test-integration` with a comment, so both decision-4 and the ticket stay true.
- Full `MigrateDown` leaves `schema_migrations` with no row (golang-migrate nil version -1), so the test asserts that rather than version 0.
- `go test -race -tags=integration ./...` stays module-wide (the recipe is the generic integration entry point; only db/postgres has tagged files today).

Evidence:
- `gofmt -s -l .` clean; `go build ./...`; `go vet ./...`; `go vet -tags=integration ./...` all clean.
- Cold-cache `go test -race ./...`: 85 packages ok, 0 failures; `go test -v ./db/postgres` reports `[no test files]` (tagged file excluded by default).
- Real integration run (not compile-only): started a throwaway PostgreSQL 17.5 server with `github.com/fergusstrange/embedded-postgres` in a temporary /tmp module (never added to hex go.mod), exported HEX_TEST_POSTGRES_DSN, then `go test -race -count=1 -tags=integration -v ./db/postgres` -> 6/6 PASS (TestMigrate_appliesAllUp, _isIdempotent, TestMigrateDown_reversesAll, TestMigrateSteps_movesVersionOneAtATime, TestMigrate_missingDirFails, TestMigrate_brokenMigrationSurfacesDirtyVersion). `just test-integration` (same server via the recipe default) exited 0. After the runs, `SELECT count(*) FROM pg_database WHERE datname LIKE 'hex_test_%'` = 0 and no sessions remained.
- Skip path: with HEX_TEST_POSTGRES_DSN unset, `go test -tags=integration ./db/postgres` -> 6 SKIP, PASS.
- Not verified locally: `just postgres-up`/`postgres-down` and the GitHub Actions service-container wiring (no Docker/container runtime on this machine); compose.yaml and ci.yml were YAML-parsed and reviewed by reading. The CI `integration` job is therefore the first real run of the compose-equivalent service. `golangci-lint` is unavailable locally, so lint is deferred to CI.
- Independent reviewer subagent: 6/6 ACs PASS, 0 blocking findings (mutation-tested the suite with an overlay: 5/5 seeded regressions caught).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added `db/postgres/migrate_integration_test.go` (`//go:build integration`, `package postgres_test`) covering up/idempotent/down/steps/missing-dir/broken-migration+dirty-version, with all SQL in real embedded files under `db/postgres/testdata/` (migrations, deliberately broken migration, catalog/DDL queries). Each test provisions and drops a uniquely named database via a maintenance connection, so the suite is t.Parallel-safe. Added `compose.yaml` (postgres:17-alpine, healthcheck, host port 5433), `just postgres-up`/`postgres-down`/`test-integration` (plus the decision-4 `postgres-test` alias), a qa `go vet -tags=integration ./...` step, and an ubuntu-only CI `integration` job running the same recipe against the same pinned image. `github.com/lib/pq` moved to a direct dependency (test-only import; already in the graph via golang-migrate) and the AGENTS.md/CONTRIBUTING.md testing docs were updated.

Why: db/postgres shipped with zero coverage while db/sqlite had full migration tests; decision-4 settled on a compose fixture + DSN gate rather than testcontainers.

Verification: gofmt clean, go build, go vet (default and -tags=integration), cold-cache `go test -race ./...` 85 ok/0 fail, default run of db/postgres reports no test files, unset DSN yields 6 skips, and a real run against a throwaway PostgreSQL 17.5 (embedded-postgres harness in /tmp, not added to go.mod) passed 6/6 with `just test-integration` exit 0 and zero leaked databases.

Risks: `just postgres-up`/service-container wiring is unverified locally (no Docker); CI is the first real compose-equivalent run. Image pin is a tag, not a digest. `golangci-lint` unavailable locally, so `just lint`/`just check` remain CI's gate. Out of scope: `dir == ""` default and iofs/driver error paths remain untested.
<!-- SECTION:FINAL_SUMMARY:END -->
