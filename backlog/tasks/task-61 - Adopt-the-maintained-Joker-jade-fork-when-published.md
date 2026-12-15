---
id: TASK-61
title: Adopt the jade compiler fork once it has a compiler release
status: To Do
assignee: []
created_date: '2026-12-05T17:10:00Z'
updated_date: '2026-12-15T17:15:00Z'
labels:
  - feature
  - wiki
  - view
  - icebox
milestone: m-3
dependencies:
  - TASK-114
ordinal: 61000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The fork repository is initialized (../jade, c84a879), but its compiler work is not complete. This hex task is adoption only: pin a tagged fork version, swap hex/view/jade to the fork, add an FS-aware adapter, integrate site/render over the theme overlay FS, and add loop/attribute theme tests. It must not absorb fork parser/emitter work, Lua data-file integration, or optional theme conversion.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A tagged jade compiler release is pinned in hex/go.mod and hex/view/jade uses it; dependency justification is recorded.
- [ ] #2 Hex/view exposes an FS-aware adapter (for example viewjade.New(fsys)) while package-level Preprocess remains compatible.
- [ ] #3 Site/render builds the compiler over the theme overlay FS and a loop-bearing .pug theme test passes; .jade remains alias coverage.
- [ ] #4 HTMX/Alpine/Tailwind attribute fixtures pass through the hex integration.
- [ ] #5 The default view engine remains html/template; decision-9 and the wrapped-libraries reference are updated only for the adoption contract.
- [ ] #6 Scoped Lua template script functions are merged alongside jade.RuntimeFuncMap for Pug templates, and Pug calls to script functions are covered by integration tests.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Fork status (2026-12-08): initialized in ../jade at c84a879 (module github.com/jordanbrauer/jade, Go 1.26.11, CI, README, Backlog.md), with docs reconciled at a0076bf. The compiler is not release-ready: fork TASK-2..TASK-10 cover fixtures, each/scope, includes/extends, attributes, diagnostics, B and release.

Do not start this adoption task until the fork has a tagged compiler release whose loop/include/attribute tests pass. Optional docs/wiki theme conversion belongs in a separate decision; hex keeps html/template as the default.
<!-- SECTION:NOTES:END -->
