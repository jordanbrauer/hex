---
id: decision-2
title: 'Examples CI strategy: go.work workspace vs dedicated CI job'
date: '2026-12-04T21:05:00Z'
status: proposed
---
## Context

`examples/swapi`, `examples/bare-hex-app`, and `examples/ai-lua` each carry
their own `go.mod` and are not built by root CI (`go build ./...` skips
nested modules). They have already drifted once — ef27a1a fixed an
incomplete go.mod/go.sum in bare-hex-app. Every framework API change risks
silently breaking the examples that serve as the project's front door.

Linked work: TASK-9.

## Decision

Pending. Options:

1. **`go.work` workspace at repo root.** Examples join the workspace and are
   built by root `just build` / `just test`. Pros: drift becomes impossible;
   one command covers everything. Cons: workspace mode changes resolution
   semantics for local dev; consumers copying example go.mod files may be
   confused; `go.work` must be kept out of module consumers' way (it is
   git-committable but ignored by downstream importers).
2. **Dedicated CI job per example (matrix).** Each example gets
   `go build ./... && go test ./...` in its own directory on CI. Pros:
   examples stay exactly like real consumer apps (own go.mod, pinned hex
   version replaced via `replace` directive); no workspace side effects.
   Cons: more workflow YAML; local `just check` still misses them unless a
   recipe is added.
3. **Status quo + release-time check.** Cheapest; drift discovered late.

Leaning: option 2 with a `just examples` recipe folded into `just check`,
so examples are verified with consumer-realistic module setups.

## Consequences

Until decided, examples can silently rot; TASK-9 is blocked.
