---
id: decision-2
title: 'Examples CI strategy: go.work workspace vs dedicated CI job'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

`examples/swapi`, `examples/bare-hex-app`, and `examples/ai-lua` each carry
their own `go.mod` and are not built by root CI (`go build ./...` skips
nested modules). They have already drifted once — ef27a1a fixed an
incomplete go.mod/go.sum in bare-hex-app. Every framework API change risks
silently breaking the examples that serve as the project's front door.

Linked work: TASK-9.

## Decision

**Option 2 — per-example CI job backed by a shared `just examples` recipe.**
No `go.work`.

Each example keeps its own module and its existing
`replace github.com/jordanbrauer/hex => ../..` directive, so examples are
built exactly as a consumer would build them. `just examples` iterates the
nested directories containing a `go.mod` and runs `go build ./...`,
`go vet ./...` and `go test ./...` in each; it is folded into `just check`.
CI adds one job that runs the same recipe, so local and remote cannot
disagree about what "examples pass" means. `examples/ai-lua` stays covered
by the root module; `examples/wiki` belongs to the frontend/site CI work
(TASK-79/81).

Rejected: option 1 (`go.work`) — a second resolution path competing with
the per-example `replace` directives, for no gain over a five-line loop.
Option 3 — the drift `ef27a1a` repaired is exactly what this prevents.

## Consequences

- TASK-9 implements: `just examples` recipe (skip network-dependent tests
  behind `-short` where needed), fold into `just check`, CI job, README/
  CONTRIBUTING mention.
- New examples must appear in the loop automatically (glob the nested
  `go.mod` files; no hand-maintained list).
- The gate gets slower by one example build per example module; acceptable
  for two modules and a cheap warm cache.
## Consequences

Until decided, examples can silently rot; TASK-9 is blocked.
