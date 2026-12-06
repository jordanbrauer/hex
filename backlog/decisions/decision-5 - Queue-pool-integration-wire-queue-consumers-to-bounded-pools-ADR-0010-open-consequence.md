---
id: decision-5
title: 'Queue-pool integration: wire queue consumers to bounded pools (ADR-0010 open consequence)'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

ADR-0010 (pool wraps pond) deferred integration between `hex/queue`
consumers and `hex/pool`: today a queue consumer processes jobs with
whatever concurrency the consumer loop provides, and a consumer wanting
bounded fan-out must wire `hex/pool` by hand. The ADR records this as a
deliberate deferral; no task tracked it until now.

Linked work: TASK-27.

## Decision

**Option 1 — first-class bounded concurrency via `jobs.WithConcurrency(n)`,
backed by `hex/pool`.**

`Runner.Start` creates a pool when `n > 1`; the queue callback submits the
job and waits for it, so acknowledgement, retry, backoff and dead-letter
semantics are exactly as today — only the number of concurrently executing
handlers is bounded. Default remains `1` (current behaviour), `Stop`
drains in-flight tasks before closing the subscription, and a full pool
provides natural backpressure instead of unbounded goroutines.

The dependency direction is deliberate and acyclic: `queue/jobs → pool`
(and `pool` never imports queue). Recorded as the resolution of ADR-0010's
open consequence.

Rejected: option 2 (recipe) — the framework is opinionated; every consumer
rewriting the same semaphore glue is the outcome we already have. Option 3
— the consequence has been open since ADR-0010 without a consumer forcing
it, which is not a plan.

## Consequences

- TASK-27 implements the option, its docs, and an ADR-0010 consequence
  amendment (no new ADR; ADR-0010 already owns the deferral).
- Tests: bound is never exceeded (instrumented handlers), default stays
  serial, retry/DLQ behaviour unchanged under concurrency, `Stop` drains,
  pool-full backpressure instead of message drops.
- `Runner` owns the pool lifecycle (create at Start, release at Stop); no
  new package-level state or coupling beyond the import.
## Consequences

Until decided, TASK-27 stays open and the ADR-0010 consequence remains
unresolved.
