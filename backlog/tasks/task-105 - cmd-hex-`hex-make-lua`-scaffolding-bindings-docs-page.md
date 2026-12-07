---
id: TASK-105
title: 'cmd/hex: `hex make lua` scaffolding + bindings docs page'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T01:15:00Z'
labels:
  - lua
  - scaffolder
  - docs
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
ordinal: 105000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 follow-through. Add a `hex make lua <pkg>` generator (or equivalent) that scaffolds a new binding package in the Cobra-module shape: `<pkg>/lua/module.go` with `New(bindings) *lua.Module`, private function constructors, `module.md`/`docs/<func>.md` metadata files, `//go:embed` wiring, provider registration snippet above the relevant marker, and a generated-stub placeholder. Follow the add-generator skill/marker contract; add generator tests using the existing temp-project harness.

Also add a `docs/wiki/content` bindings page: how modules are shaped, how to add a function, how stubs/docs are generated (`hex gen-lua`, `just lua-check`), and the tuple error convention.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex make lua` scaffolds a compiling binding package in the module-descriptor shape with metadata files and provider wiring; generator tests cover it.
- [ ] #2 Scaffolded output passes `go build ./...` and is covered by init/make harness tests.
- [ ] #3 A docs/wiki bindings page documents the shape, adding a function, stub generation and the (value, err) convention.
- [ ] #4 Markers remain intact; manpages regenerated if the command tree changes.
<!-- AC:END -->
