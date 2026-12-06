---
id: TASK-6
title: Revisit container goroutine-ID cycle detection
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T22:19:00Z'
labels:
  - tech-debt
milestone: m-0
dependencies: []
references:
  - container/goid.go
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
container detects resolution cycles by parsing runtime.Stack for goroutine IDs on every Make — documented as intentional but hacky and slow. Evaluate alternatives (context-carried resolution chain, or making cycle detection opt-in for tests).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Container shares one *state (bindings, singletons, their mutexes); Make creates a derived *Container carrying an immutable chain allocated with exact capacity (copy, never append onto the parent slice). container/goid.go, the resolving map and cycleMu are deleted; no runtime.Stack use remains.
- [ ] #2 Cycle detection reports direct and indirect cycles with the same message format as today (container: cyclic dependency detected: a -> b -> a) and returns an additive typed *CycleError carrying Path; errors.Is(err, ErrCycle) and errors.As(*CycleError) both work.
- [ ] #3 Sibling resolutions cannot alias chain backing arrays: a diamond graph resolved concurrently from N goroutines is -race clean and each sibling sees only its own path (pinned by a test).
- [ ] #4 Public API is unchanged apart from the additive CycleError type + ErrCycle sentinel: Factory, Make, Make[T], Must, Bind, Singleton, Has, Count, List signatures identical; Singleton wiring still flows the derived container into the factory; existing tests pass unchanged.
- [ ] #5 Package doc states the new rule: the container handed to a factory is scoped to that resolution (retaining it and calling Make later sees a stale chain), pinned by a documented test.
- [ ] #6 BenchmarkMake before/after recorded in the ticket notes (baseline measured on the pre-change commit); gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-3 resolved 2026-12-06 (option 2, refined): per-call chain on a derived container; no goroutine-ID parsing; Factory/Make signatures unchanged. Owner also approved a typed CycleError + ErrCycle sentinel (message preserved exactly) and NO depth cap, after reviewing samber/do v2.1.0 (which carries an invokerChain on a per-resolution virtual scope and detects via contains(chain, name)).
<!-- SECTION:NOTES:END -->
