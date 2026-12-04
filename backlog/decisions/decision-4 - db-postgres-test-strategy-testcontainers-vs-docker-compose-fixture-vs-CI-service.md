---
id: decision-4
title: 'db/postgres test strategy: testcontainers vs docker-compose fixture vs CI service'
date: '2026-12-04T21:05:00Z'
status: proposed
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

Pending. Options:

1. **testcontainers-go.** Tests spin up postgres containers on demand. Pros:
   hermetic, works locally and in CI identically, the ecosystem standard.
   Cons: new heavyweight test-only dependency; requires Docker on dev
   machines; slow.
2. **docker-compose fixture.** A committed compose file + `just` recipe;
   tests skip unless `HEX_TEST_POSTGRES_DSN` is set. Pros: no new Go deps;
   explicit. Cons: "works on my machine" drift; CI must still wire the
   service.
3. **GitHub Actions postgres service only.** Tests skip locally without a
   DSN, run against the CI service. Pros: zero local requirements, simplest
   CI. Cons: local `just test` never exercises postgres — the gap that
   created this problem persists for offline dev.

## Consequences

Until decided, TASK-2 is blocked and postgres support ships untested in a
framework whose ADR-0004 promises driver-agnosticism.
