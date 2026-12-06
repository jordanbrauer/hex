---
id: decision-3
title: 'Container cycle detection: keep goroutine-ID parsing vs context-carried chain vs opt-in'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

`hex/container` detects resolution cycles by parsing `runtime.Stack` for the
goroutine ID on every `Make` (`container/goid.go`). It works and is tested,
but it is hacky (depends on stack-frame text format), costs a stack capture
per resolution on the framework's hottest path, and the `resolving` map
grows per goroutine with cleanup only via defer.

Linked work: TASK-6.

## Decision

**Option 2, refined — the resolution chain travels with the call, not with
a goroutine ID.**

`Container` splits into shared `*state` (bindings, singletons, their
mutexes) plus a per-call `chain []string`. `Make` checks `name` against its
own chain, then passes a derived container (`state` + a freshly allocated
chain) to the factory. `Factory`, `Make`, generics and every public
signature stay unchanged; `container/goid.go` and the `resolving` map are
deleted.

Why this is safe under concurrency: the chain is never shared or mutated —
each `Make` allocates its own slice and container, so goroutine-locality is
structural rather than inferred from `runtime.Stack`. Shared maps stay
behind the existing mutex, unchanged. Consequence to document: the
container handed to a factory is scoped to that resolution; retaining it
beyond the call sees a stale chain.

The recorded option 2 claimed a `Factory` signature break; it is not
needed because `Factory` already receives `*Container`.

Rejected: option 1 (permanent reliance on undocumented runtime format plus
a stack capture per resolution); option 3 (prod cycles degrade to hangs).

## Consequences

- TASK-6 implements: state/chain split, cycle error keeps the formatted
  path, `goid.go` deleted, tests for direct + indirect cycles, concurrent
  resolution, and chain non-aliasing (sibling resolutions don't interfere).
- `Make` allocates a small container + chain per resolution; no stack
  capture, no global cycle lock. Benchmarks before/after recorded in the
  task.
- No API break, so this can land in m-0 without a deprecation path.
## Consequences

Until decided, TASK-6 stays open. If option 2 is chosen it should land
before 1.0 while breaking changes are still acceptable.
