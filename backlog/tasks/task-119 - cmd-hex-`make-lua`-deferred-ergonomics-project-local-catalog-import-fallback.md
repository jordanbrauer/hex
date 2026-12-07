---
id: TASK-119
title: >-
  cmd/hex: `make lua` deferred ergonomics (project-local catalog + import
  fallback)
status: To Do
assignee: []
created_date: '2026-12-07T18:39:00Z'
updated_date: '2026-12-07T22:17:00Z'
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
Owner clarification (2026-12-07): applications must be able to generate their own Teal definition files for their own Lua modules. Today they cannot: `hex gen-lua` is compiled into the CLI with a hard-coded framework catalog, so it cannot see a consumer package; `make lua` only emits a placeholder .d.tl. Do NOT solve this by injecting app entries into the hex CLI catalog - Go cannot discover app packages at runtime.

Fix with a consumer-local generator: (1) expose the stub renderer as a supported public API (e.g. lua.Module.StubSource() or a lua/gen package) so apps do not import cmd/hex internals; (2) `hex make lua` scaffolds a local //go:generate helper (e.g. <pkg>/lua/gen/main.go + generate directive) that imports the app descriptor and writes <pkg>/lua/<module>.d.tl; (3) document the end-to-end consumer flow: make lua -> provider registration -> require("mymodule") -> go generate -> Teal type-check; no framework catalog edits. Also fix the single-line app/boot.go shape by wiring it correctly or rejecting it before any files are written (no partial scaffold).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A supported public renderer (lua.Module.StubSource or lua/gen) turns a descriptor into Teal stub source without importing cmd/hex internals.
- [ ] #2 `hex make lua` scaffolds a consumer-local stub generator (//go:generate helper or equivalent) that writes the app module .d.tl from its own descriptor; no framework catalog edits.
- [ ] #3 The generated consumer project builds/tests, require("mymodule") works, go generate produces a stub that Teal type-checks, and docs show the end-to-end flow.
- [ ] #4 A single-line `app/boot.go` is either wired correctly or rejected before any files are written; no partial scaffold is left behind.
- [ ] #5 Harness tests cover consumer module registration, local stub generation, both boot.go shapes, and the dry-run path. No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Consumer-local generation is required (owner, 2026-12-07). The hex CLI cannot load app packages; the supported path is a generated local helper + public renderer. The framework genlua catalog stays built-in-only; TASK-118 completeness applies to framework modules only.
<!-- SECTION:NOTES:END -->
