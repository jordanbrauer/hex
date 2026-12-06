---
id: decision-4
title: 'db/postgres test strategy: testcontainers vs docker-compose fixture vs CI service'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

`db/postgres/postgres.go` is implemented but has zero tests, while
`db/sqlite` enjoys full migration tests against real embedded testdata.
Postgres can't follow the sqlite pattern — it needs a live server. Note the
distinction from doc-2's icebox: "Testcontainers helpers" as a *framework
package* is deferred, but this decision is about what hex's *own test suite*
uses internally.

Linked work: TASK-2.

## Decision

**Option 2 — a committed, pinned Docker Compose fixture plus a DSN gate.**

`compose.yaml` pins one postgres image; `just postgres-up` / `just
postgres-test` wrap it. Tests are written against `HEX_TEST_POSTGRES_DSN`
and skip cleanly when it is unset, so `just test` stays dependency-free
while `just postgres-test` exercises real migrations locally. CI adds one
job with a matching service container and the same DSN, so local and CI
run identical test bodies; only provisioning differs.

Owner follow-up (non-blocking, to settle at TASK-2): keep integration tests
as an explicitly runnable out-of-band suite rather than entangled with the
unit run — idiomatic options are a `//go:build integration` tag or
`testing.Short()` gating, with `just test-integration` as the entry point.
TASK-2 should pick one and document it; the DSN check stays as the second
gate either way.

Rejected: option 1 (testcontainers-go) — a heavyweight docker-client
dependency tree purchases hermeticity CI already provides for free.
Option 3 — permanently leaves postgres untested locally.

## Consequences

- TASK-2 implements: `compose.yaml`, just recipes, `HEX_TEST_POSTGRES_DSN`
  gate, migration tests mirroring `db/sqlite` (up, down, idempotent
  re-run, failing migration), CI service job.
- Module graph stays free of docker/testcontainer dependencies.
- Pinned image version is the single source of drift control; bump it in
  both compose and CI together (a note in the recipe).
## Consequences

Until decided, TASK-2 is blocked and postgres support ships untested in a
framework whose ADR-0004 promises driver-agnosticism.
