---
id: TASK-212
title: 'bdd/lua: Lua/Teal Gherkin step authoring and embedded suite loader'
status: To Do
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T16:11:00Z'
labels:
  - bdd
  - lua
  - feature
milestone: m-18
dependencies:
  - TASK-93
ordinal: 212000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement the accepted decision-26 Lua step authoring layer: descriptor-backed hex/bdd/lua authoring surface (given/when/then/step style), arity dispatch to gobdd shims, declared docstring/data-table parameters, embedded fs.FS loading of features/steps and suite trees with preserved nested paths, Lua page/action require resolution, per-suite fresh environment + per-scenario state, Lua errors/tracebacks mapped to test failures, print/log capture, Teal type-checking against generated stubs, and preflight feature-step validation. Go steps remain fully supported and coexist with Lua steps; no Gherkin runner rewrite.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/bdd/lua provides a descriptor-backed Lua/Teal authoring module (with generated Teal stub/catalogue/lua-check entry and docs) supporting step registration with arity dispatch, captures, data tables, and doc strings; existing Go AddStep APIs remain fully usable.
- [ ] #2 Embedded suite/step loading uses fs.FS directly (TASK-93 semantics), preserves nested suite paths without flattening, maps features/steps/*.lua and features/<suite> trees, and resolves features/pages/*.lua and features/actions/*.lua modules for require().
- [ ] #3 Each suite gets a fresh Lua environment; scenario state is cleared per scenario; Lua errors/panics surface as test failures with tracebacks; print/log output is captured; unknown/undefined feature steps are reported together before Run; Teal step files type-check against stubs.
- [ ] #4 Black-box tests/fixtures cover Lua and Teal steps, Go+Lua coexistence, captures/coercion, doc strings/data tables, embedded nested suites, require pages/actions, per-scenario state, errors/preflight, cleanup, architecture boundaries, and no-Go-recompile flows.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design descriptor-backed bdd/lua authoring API and arity dispatch shims over gobdd constraints. 2. Add embedded suite/step/page/action loader over fs.FS with fresh env/state and require path mapping. 3. Implement preflight validation, errors/log capture, Teal/Fennel support and generated stubs/docs. 4. Add fixtures/black-box tests and integration with existing Go suites; run gates, review, commit.
<!-- SECTION:PLAN:END -->
