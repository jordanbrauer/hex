---
id: TASK-103
title: 'lua: generate Teal stubs from module descriptors + drift gate'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T01:15:00Z'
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
- [ ] #1 `hex gen-lua` writes every `<pkg>/lua/<module>.d.tl` from descriptor metadata; no hand-written stubs remain.
- [ ] #2 Generated files carry a DO NOT EDIT header naming the generator; `hex.3` regenerates byte-identically from them.
- [ ] #3 `just lua-check` + CI fail on drift; the check is documented in AGENTS/CONTRIBUTING.
- [ ] #4 A Teal type-check test (lua/teal.Check) runs a sample script per module against the generated stubs.
- [ ] #5 No new module dependencies; gofmt/vet/race green.
<!-- AC:END -->
