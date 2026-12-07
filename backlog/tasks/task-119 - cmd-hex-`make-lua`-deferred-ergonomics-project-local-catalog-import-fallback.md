---
id: TASK-119
title: >-
  cmd/hex: `make lua` deferred ergonomics (project-local catalog + import
  fallback)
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
Owner design (2026-12-07): generalise the generators into a reusable `hex/gen` library and expose them as `<bin> gen man` / `<bin> gen lua` commands on every hex app. The hex CLI hides them; consumer apps show them (option). Do not inject app entries into the hex CLI catalog - each app compiles its own catalog.

Catalog: `hex/gen` exposes the framework catalogue as a base (`FrameworkCatalog`), and an app catalogue extends it the way the bootstrap provider list does. `hex make lua` / `init` scaffolds an app-local catalogue (descriptors with output paths) that starts with the framework modules and lets users comment/remove entries like they do providers. `myapp gen lua` uses the app catalogue; framework stubs remain embedded in hex packages, app modules get generated `.d.tl` files locally. Runtime installation stays provider-driven; whether the catalogue should also drive runtime module installation is an open question (see notes).

Also fix the single-line `app/boot.go` shape before any files are written (no partial scaffold). Docs show the end-to-end consumer flow: make lua -> provider registration -> require("mymodule") -> myapp gen lua -> Teal type-check.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 `hex/gen` exists as a reusable library exposing the framework catalogue and renderers for Lua stubs and manpages; `cmd/hex` and consumer apps use the same code.
- [ ] #2 `<bin> gen man` and `<bin> gen lua` are available on apps; hidden in the hex CLI, visible (or configurable) in consumer apps. gen-man walks the passed root tree, gen-lua uses the passed catalogue.
- [ ] #3 An app catalogue extends the framework base (default: framework modules listed, comment/remove UX like the provider list) and generates app-owned `.d.tl` stubs locally; framework stubs stay embedded. `after all: runtime installation remains provider-driven`
- [ ] #4 `hex make lua` scaffolds/updates the app catalogue and command wiring above the commands marker; the generated project builds/tests, require("mymodule") works, and the generated stub Teal type-checks. Docs show the flow.
- [ ] #5 A single-line `app/boot.go` is wired correctly or rejected before any files are written; harness tests cover both shapes and the dry-run path. No new dependencies; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Open question (2026-12-07): the catalogue so far is a generation/docs catalogue (descriptors + output paths). Runtime installation remains provider-driven because descriptors are schema-only (New(zeroBindings)); making the catalogue authoritative for runtime would mean holding provider constructors/bindings, more like boot.go than a descriptor list. Decide whether to keep it generation-only or introduce an explicit install catalogue later.
<!-- SECTION:NOTES:END -->
