---
id: TASK-103
title: 'lua: generate Teal stubs from module descriptors + drift gate'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T17:12:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-102
ordinal: 103000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 item 3. Add `hex gen-lua`: an explicit catalog of `func() *lua.Module` constructors (one per binding package) is rendered through the existing generator/embedfs machinery into each package's `<module>.d.tl`, with a generated-file header. Keep `hex.3` flowing from those stubs via the existing genman parser (verify its line-based parser accepts the generated shape; extend the generator rather than hand-editing stubs).

Also add `just lua-check` (regenerate + `git diff --quiet`) and wire it into the lint/CI docs gate, so stub drift fails like manpage drift. Generate stubs for every existing module, including `ai` (`agent`) and `site`, which have none today. Only stubs are generated — no glue codegen.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex gen-lua` exists as a hidden command with an explicit catalog of `func() *lua.Module` constructors; it writes each descriptor-backed module stub to `<pkg>/lua/<module>.d.tl` with a DO NOT EDIT header. Cache is the reference; legacy modules keep hand-written stubs until TASK-104.
- [ ] #2 The generated cache stub is valid Teal, accepted by the existing genman parser, embedded by cache/lua unchanged, and hex.3 regenerates byte-identically from it.
- [ ] #3 `just lua-check` regenerates and fails on `git diff` drift; it runs in the lint/CI gate and is documented in AGENTS/CONTRIBUTING.
- [ ] #4 A Teal type-check test (lua/teal.Check) runs a sample script against the generated cache stub.
- [ ] #5 No new module dependencies; gofmt clean, go vet, go test -race ./..., just examples, and gen-man drift checks green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Scope corrected at pickup (2026-12-07): only cache has a decision-18 module descriptor today; the other bindings keep their hand-written stubs until TASK-104 migrates them. The generator must be catalog-driven so new descriptors are picked up as they land, but "no hand-written stubs remain" is TASK-104/112 work, not this ticket. ai sites stub is deferred to TASK-104 (ai module migration) and site to TASK-112 (site/lua bridge).
<!-- SECTION:NOTES:END -->
