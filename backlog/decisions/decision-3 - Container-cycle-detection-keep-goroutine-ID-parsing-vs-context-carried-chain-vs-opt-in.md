---
id: decision-3
title: 'Container cycle detection: keep goroutine-ID parsing vs context-carried chain vs opt-in'
date: '2026-12-04T21:05:00Z'
status: proposed
---
## Context

`hex/container` detects resolution cycles by parsing `runtime.Stack` for the
goroutine ID on every `Make` (`container/goid.go`). It works and is tested,
but it is hacky (depends on stack-frame text format), costs a stack capture
per resolution on the framework's hottest path, and the `resolving` map
grows per goroutine with cleanup only via defer.

Linked work: TASK-6.

## Decision

Pending. Options:

1. **Keep as-is, document harder.** The cost only matters for pathological
   resolution rates; correctness beats elegance here. Pros: zero churn.
   Cons: permanent reliance on an undocumented runtime detail.
2. **Context-carried resolution chain.** Thread a resolution path through
   `Factory` calls (e.g. factories receive a resolver scoped to the current
   chain). Pros: explicit, fast, no runtime parsing. Cons: changes the
   `Factory` signature or requires a parallel API — a breaking change to the
   framework's core contract; pre-1.0 is the time to do it if ever.
3. **Opt-in detection.** Cycle detection only in tests / when a debug flag
   is set; production `Make` skips the check. Pros: hot path becomes free.
   Cons: cycles surface as deadlocks/stack overflows in prod instead of
   clean errors.

## Consequences

Until decided, TASK-6 stays open. If option 2 is chosen it should land
before 1.0 while breaking changes are still acceptable.
