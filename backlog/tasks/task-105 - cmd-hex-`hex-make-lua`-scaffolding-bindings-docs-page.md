---
id: TASK-105
title: 'cmd/hex: `hex make lua` scaffolding + bindings docs page'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T01:20:00Z'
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
- [ ] #1 `hex make lua <package>` scaffolds `<pkg>/lua/module.go` (Cobra-style New(bindings) *lua.Module, private constructors, one documented example function with typed args/returns using the (value, err) convention), `module.md`, `docs/<func>.md`, and a black-box test, following the add-generator skill (Blueprint/WireSpec, embedded templates, harness tests, --dry-run/JSON report, force semantics).
- [ ] #2 Provider wiring is explicit and safe: `--provider` scaffolds `<pkg>/lua/provider` (module installed in Register, soft no-op without a shared lua environment); the generator inserts its registration above `// hex:providers` only when that marker exists, otherwise prints the install snippet instead of patching arbitrary Go.
- [ ] #3 The scaffolded package compiles (go build ./...), its tests pass, `hex gen-lua` emits its Teal stub with no hand-written .d.tl, and `just lua-check` is clean.
- [ ] #4 Generated code follows repo conventions (no import aliases unless forced, full-sentence docstrings, embedded docs files, markers intact); manpages regenerated for the new command and docs/man drift-free.
- [ ] #5 A docs/wiki bindings page documents module shape, adding a function, stub generation and the (value, err) convention.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Generator fidelity is part of the contract (2026-12-06): it must follow `.agents/skills/add-generator/SKILL.md` — Blueprint + WireSpec where wiring is marker-based, templates under `cmd/hex/infrastructure/embedfs/templates/`, temp-project harness tests, --dry-run/--format report, force semantics — not a one-off script. It depends on TASK-102/103 so the scaffold encodes the final module/stub shape rather than guessing. Wiring is explicit: scaffold `<pkg>/lua/provider` when asked; insert above `// hex:providers` only in projects that have the marker; otherwise print the install snippet.
<!-- SECTION:NOTES:END -->
