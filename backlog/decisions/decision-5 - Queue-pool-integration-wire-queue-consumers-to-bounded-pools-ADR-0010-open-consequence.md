---
id: decision-5
title: 'Queue-pool integration: wire queue consumers to bounded pools (ADR-0010 open consequence)'
date: '2026-12-04T21:05:00Z'
status: proposed
---
## Context

ADR-0010 (pool wraps pond) deferred integration between `hex/queue`
consumers and `hex/pool`: today a queue consumer processes jobs with
whatever concurrency the consumer loop provides, and a consumer wanting
bounded fan-out must wire `hex/pool` by hand. The ADR records this as a
deliberate deferral; no task tracked it until now.

Linked work: TASK-27.

## Decision

Pending. Options:

1. **First-class integration.** `queue/jobs` gains a concurrency knob backed
   by `hex/pool` (e.g. `jobs.WithPool(p)` or `WithConcurrency(n)` creating
   an internal pool). Pros: batteries-included, matches the framework's
   opinionated stance. Cons: couples two packages; pool semantics (groups,
   context cancellation) must map cleanly onto job ack/nack.
2. **Documented recipe only.** Show the manual wiring in doc-1 / package
   docs, keep packages decoupled. Pros: zero coupling. Cons: every consumer
   re-implements the same glue.
3. **Defer again, explicitly.** Revisit when a consumer app (Phase 20/21)
   actually needs it. Pros: demand-driven. Cons: the gap stays invisible.

## Consequences

Until decided, TASK-27 stays open and the ADR-0010 consequence remains
unresolved.
