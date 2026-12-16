---
id: TASK-6
title: Revisit container goroutine-ID cycle detection
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T22:27:00Z'
labels:
  - tech-debt
milestone: m-0
dependencies: []
references:
  - container/goid.go
  - container/container.go
  - .backlog/decisions/decision-3
ordinal: 6000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
container detects resolution cycles by parsing runtime.Stack for goroutine IDs on every Make — documented as intentional but hacky and slow. Evaluate alternatives (context-carried resolution chain, or making cycle detection opt-in for tests).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Container shares one *state (bindings, singletons, their mutexes); Make creates a derived *Container carrying an immutable chain allocated with exact capacity (copy, never append onto the parent slice). container/goid.go, the resolving map and cycleMu are deleted; no runtime.Stack use remains.
- [x] #2 Cycle detection reports direct and indirect cycles with the same message format as today (container: cyclic dependency detected: a -> b -> a) and returns an additive typed *CycleError carrying Path; errors.Is(err, ErrCycle) and errors.As(*CycleError) both work.
- [x] #3 Sibling resolutions cannot alias chain backing arrays: a diamond graph resolved concurrently from N goroutines is -race clean and each sibling sees only its own path (pinned by a test).
- [x] #4 Public API is unchanged apart from the additive CycleError type + ErrCycle sentinel: Factory, Make, Make[T], Must, Bind, Singleton, Has, Count, List signatures identical; Singleton wiring still flows the derived container into the factory; existing tests pass unchanged.
- [x] #5 Package doc states the new rule: the container handed to a factory is scoped to that resolution (retaining it and calling Make later sees a stale chain), pinned by a documented test.
- [x] #6 BenchmarkMake before/after recorded in the ticket notes (baseline measured on the pre-change commit); gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add BenchmarkMake (a -> b -> c) and measure the pre-change baseline (goid path).
2. Split Container into shared *state + per-call immutable chain; Make derives a container via extend() (exact-capacity copy).
3. Delete container/goid.go, the resolving map, cycleMu and runtime.Stack use.
4. Add CycleError/ErrCycle keeping the exact "a -> b -> a" message; document the resolution-scoped container rule in the package doc.
5. Add black-box tests: indirect cycle (a -> b -> c -> a) with exact string + errors.Is/As, diamond graph under -race with no false cycles, sibling cycle paths, stale retained container.
6. Re-run benchmark, gofmt, go vet, go test -race ./..., independent review, then commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-3 resolved 2026-12-06 (option 2, refined): per-call chain on a derived container; no goroutine-ID parsing; Factory/Make signatures unchanged. Owner also approved a typed CycleError + ErrCycle sentinel (message preserved exactly) and NO depth cap, after reviewing samber/do v2.1.0 (which carries an invokerChain on a per-resolution virtual scope and detects via contains(chain, name)).

Implementation: Container now holds *state (mutex, bindings, singletons) plus an immutable per-call chain []string. Make looks the factory up via state.lookup, checks slices.Contains(c.chain, name), returns &CycleError{Path: append(slices.Clone(c.chain), name)}, then calls the factory with &Container{state: c.state, chain: extend(c.chain, name)}. extend allocates make([]string, len+1) and copies — never append on the parent slice. container/goid.go, the resolving map, cycleMu and all runtime.Stack use are gone. Added ErrCycle sentinel + *CycleError{Path []string} with Unwrap(); public signatures unchanged. Package doc states the resolution-scoped container rule.

BenchmarkMake (nested a -> b -> c), Apple M5, go1.27.4, -benchtime 200000x -count 5. Baseline on pre-change commit c34209c (goid path): 8309/8251/8290/8303/8362 ns/op, 528 B/op, 11 allocs/op (~8.3 us/op). After: 116.7/87.4/76.2/76.4/76.7 ns/op, 224 B/op, 8 allocs/op (~77 ns/op steady state) — ~107x faster; one exact-capacity chain slice per hop instead of a runtime.Stack capture.

Tests added (all black-box, package container_test; container_test.go untouched): cycle_test.go — TestMake_indirectCycleReportsPathAndIsTyped (a -> b -> c -> a, exact string, errors.Is/As, Path), TestMake_directCycleReportsPath (self -> self), TestMake_diamondConcurrentResolutionSeesNoFalseCycles (64 goroutines x 50, no false cycles under -race), TestMake_siblingChainsStayIndependent (32 goroutines; siblings retain their own containers and re-entering their own name must report [top inner diamond <name> <name>], never the sibling's name), TestMake_retainedContainerReportsStaleCycle (pins the documented stale-chain rule). Mutation-checked: extend -> append(chain, name) fails the sibling test; factory given the parent container fails the cycle tests; plain fmt.Errorf fails the typed-error tests; chain moved onto shared state trips -race.

Known limitation, documented in the package doc (not a regression this ticket can fix): a factory that resolves through a different container (the App root) than the one it was handed starts a fresh chain, so an escaped cycle recurses until stack overflow instead of returning ErrCycle. The old goroutine-keyed detector caught that case because it keyed on the goroutine. No in-repo factory does this (all 25 production factories ignore the argument); decision-3 accepts it as the cost of the chain travelling with the call. Candidate follow-up: document it on App.Make, or add a debug-mode guard.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hex/container no longer parses runtime.Stack for goroutine IDs. Container is now {state *state, chain []string} — shared bindings/singletons behind the existing mutex, plus an immutable per-call resolution chain. Make looks the binding up in state, reports a cycle when slices.Contains(c.chain, name) (as a new *CycleError{Path} wrapping ErrCycle, message unchanged), and passes a derived &Container{state, chain: extend(c.chain, name)} to the factory, where extend allocates len+1 and copies. container/goid.go, the resolving map, cycleMu and every runtime.Stack call are deleted; no depth cap. Why: the old detector was the framework's hottest path and depended on undocumented runtime stack text; samber/do v2.1.0 does the same per-resolution chain, and Factory already receives *Container so no signature breaks. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./... green (85 packages); BenchmarkMake (a -> b -> c) 8.3 us/op / 528 B / 11 allocs before (measured on c34209c) vs 77 ns/op / 224 B / 8 allocs after; mutation checks confirm the new tests fail on chain aliasing, untyped errors, a non-derived container, and a shared mutable chain. Risks: the container a factory receives is resolution-scoped (stale chain if retained) and a factory resolving through another container (App root) escapes cycle detection — both documented in the package doc and pinned by tests.
<!-- SECTION:FINAL_SUMMARY:END -->
