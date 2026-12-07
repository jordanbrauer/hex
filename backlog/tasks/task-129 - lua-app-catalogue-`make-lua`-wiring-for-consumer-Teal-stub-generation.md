---
id: TASK-129
title: 'lua: app catalogue + `make lua` wiring for consumer Teal stub generation'
status: To Do
assignee: []
created_date: '2026-12-07T22:31:00Z'
updated_date: '2026-12-07T22:31:00Z'
labels:
  - lua
  - tooling
milestone: m-8
dependencies:
  - TASK-105
  - TASK-119
ordinal: 129000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split from TASK-119 (2026-12-07). With `hex/gen` in place, scaffold the consumer path: an app-local Lua catalogue in the generated app (a Go file listing descriptor entries with output paths) that starts from the framework catalogue and extends it, using the same comment/remove UX as the bootstrap provider list. `hex make lua` scaffolds/updates the catalogue entry and mounts `<bin> gen lua` above the commands marker (visible). `myapp gen lua` writes app-owned `.d.tl` stubs locally; framework stubs stay embedded in hex packages. Docs show make lua -> provider registration -> require("mymodule") -> myapp gen lua -> Teal type-check. Depends on TASK-119 and TASK-105.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The generated app has a catalogue that extends the framework base (framework modules listed by default; users comment/remove entries like providers).
- [ ] #2 `hex make lua` adds the app entry and mounts `<bin> gen lua`; no framework catalog edits.
- [ ] #3 `myapp gen lua` generates app-owned stubs; framework stubs are not regenerated; generated project builds/tests, require works, generated stub Teal type-checks.
- [ ] #4 Docs show the end-to-end consumer flow; harness/temp-project tests cover catalogue update and generation.
- [ ] #5 No new dependencies; gofmt/vet/race/lint green.
<!-- AC:END -->
