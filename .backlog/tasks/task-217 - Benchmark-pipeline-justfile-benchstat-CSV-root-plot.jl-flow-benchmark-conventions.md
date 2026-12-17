---
id: TASK-217
title: >-
  Benchmark pipeline: justfile + benchstat CSV + root plot.jl + flow benchmark
  conventions
status: To Do
assignee: []
created_date: '2026-12-17T18:41:00Z'
labels:
  - benchmarks
  - tooling
milestone: m-1
dependencies: []
references:
  - container/bench_test.go
  - justfile
priority: medium
type: feature
ordinal: 217000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Idiomatic Go benchmark path proven in a scratch run: `go test -bench=. -run=^$ -benchmem -count=N` -> `benchstat -format csv` -> Julia renders the PNG/SVG. Goal is a repeatable local workflow for measuring hex and consumer-app flows (boot, template preprocess/compile, Lua compile/run, request->Lua->template->response) and comparing runs before/after a change. Scratch findings to carry over: (1) `-run=^$` is required so `-bench` across `./...` does not also run the test suite; (2) benchstat CSV is one blank-line-separated table per metric (sec/op, B/op, allocs/op) with a leading `,<file>,` label line, and it drops the runtime env; (3) env (goos/goarch/cpu/pkg) must be read from the raw `go test` preamble; (4) benchstat is pinned in the justfile via `go run ...@version` outside go.mod, matching the govulncheck/vuln precedent. Placement: `plot.jl` at repo root (no `bench/` directory), generated artifacts under `dist/bench/`. Out of scope: tail-latency/SLO load testing (use an external load tool) and any harness beyond stdlib `testing.B`.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 plot.jl at repo root parses benchstat -format csv plus the raw go test preamble, rendering one facet per metric with value/CI labels and env (CPU + goos/goarch) in the title
- [ ] #2 just bench runs go test -bench -run=^$ -benchmem -count=N and saves raw output + env under dist/bench/
- [ ] #3 just bench-csv runs benchstat -format csv over saved run(s), version-pinned in the justfile outside go.mod (govulncheck precedent)
- [ ] #4 just bench-plot renders the CSV + env through julia plot.jl to dist/bench/bench.png
- [ ] #5 A/B mode: two saved runs render before/after with benchstat vs base / P annotated
- [ ] #6 Reference stage + flow benchmarks demonstrate the conventions: boot (-benchtime=10x), template compile vs render (cold/warm), Lua compile vs run, and in-process request->Lua->template->response via Echo().ServeHTTP
- [ ] #7 Conventions documented (setup outside loop / b.Loop, hermetic fixtures, -run=^$, tail-latency caveat) and bench recipes stay out of the hermetic just check gate
<!-- AC:END -->
