---
id: TASK-119
title: 'hex/gen: reusable generators and `<bin> gen man|lua` commands'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:43:00Z'
labels:
  - lua
  - scaffolder
milestone: m-8
dependencies:
  - TASK-105
ordinal: 119000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split from the original TASK-119 (2026-12-07). Build the reusable generation layer: `hex/gen` exposes the framework catalogue and renderers for (a) Lua/Teal stubs from descriptor entries and (b) manpages from a Cobra root command tree. `cmd/hex` is rewired to use it through hidden `hex gen man` / `hex gen lua` commands; consumer apps can mount the same commands (visible by default, hidden configurable) with their own catalog/root tree. Do not scaffold app catalogs or touch app/boot.go here - those are TASK-129 and TASK-130. The refactor must keep `hex.1.md`/`hex.3.md` byte-identical.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex/gen` exposes the framework catalogue plus renderers for Lua stub source and manpage markdown; cmd/hex uses the same code as consumer apps.
- [ ] #2 `hex gen man` / `hex gen lua` are hidden on the hex CLI and remain available to apps via exported command constructors with hidden/visible and name/section/intro options.
- [ ] #3 gen-man walks the passed root tree and gen-lua uses the passed catalogue/entries; no repo-root globbing or hardcoded hex paths remain in the library.
- [ ] #4 Refactor preserves current outputs byte-for-byte (`hex.1`, `hex.3`) and tests cover a generic app tree/catalogue plus the hidden/visible option.
- [ ] #5 No new dependencies; gofmt/vet/race/examples/lua-check/lint green.
- [ ] #6 `gen-man` is renamed to `gen man` (and `gen-lua` to `gen lua`) with no alias; every internal reference is updated: justfile (`man`, `lua`, `check`), CI workflows, AGENTS/CONTRIBUTING, the regen-manpages/manpage skill, and generated manpages (`hex.1`).
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Command move (2026-12-07): `hex gen-man` becomes hidden `hex gen man`; `gen-lua` becomes `hex gen lua`. No compatibility alias. TASK-119 owns the command tree + all internal reference updates; TASK-129 owns consumer app command visibility.
<!-- SECTION:NOTES:END -->
