---
id: TASK-119
title: 'hex/gen: reusable generators and `<bin> gen man|lua` commands'
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:31:00Z'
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
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Open question (2026-12-07): the catalogue so far is a generation/docs catalogue (descriptors + output paths). Runtime installation remains provider-driven because descriptors are schema-only (New(zeroBindings)); making the catalogue authoritative for runtime would mean holding provider constructors/bindings, more like boot.go than a descriptor list. Decide whether to keep it generation-only or introduce an explicit install catalogue later.
<!-- SECTION:NOTES:END -->
