---
id: TASK-112
title: 'site/lua: filter/action bridge + generated stub (decision-14, module shape)'
status: To Do
assignee: []
created_date: '2026-12-07T01:19:00Z'
updated_date: '2026-12-07T21:06:00Z'
labels:
  - lua
  - site
  - feature
milestone: m-8
dependencies:
  - TASK-102
  - TASK-111
  - TASK-123
ordinal: 112000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Lua half of decision-14, on top of TASK-111 (Go hooks registry) and the decision-18 module descriptor (TASK-102/123 ADR). Model site/lua as a module with installer semantics: `site.block` (existing), `site.filter(name, fn, priority?)`, `site.action(name, fn, priority?)`, with explicit Lua context tables (page/site) documented in the stub. Strict content-filter failures fail the build; action failures log and continue. Generate the `site` Teal stub via hex gen-lua (no hand-written stub). Load scripts from the same Source FS as blocks; keep the registry frozen after Boot.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site/lua exposes block/filter/action through the decision-18 module shape; installer semantics documented.
- [ ] #2 Lua filter registered in a fixture changes build output; failing filter fails the build; failing action logs and continues (tests).
- [ ] #3 Context table shapes match decision-14 and are covered by Teal type-checking against the generated stub.
- [ ] #4 Hex gen-lua emits the site stub; no hand-written .d.tl remains; docs/man regenerated.
- [ ] #5 Depends on TASK-111 (Go registry), TASK-102 (module shape) and TASK-123 (ADR); no new dependencies. The simple-modules migration (TASK-104) is not a prerequisite.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Ordering constraint (2026-12-07): site/provider currently creates the hooks.Registry and binds "site.hooks" in Register, but also soft-resolves "site.blocks" there; the scaffold registers site/lua/provider BEFORE site/provider so blocks exist. Lua filters/actions must register before Boot freezes the registry, so either (a) register site/provider first and defer the site.blocks resolution/extension attachment to Boot, or (b) have site/lua/provider create/bind the hooks registry when absent and site/provider reuse it. Pick one, document the boot order in provider docs/scaffold, and test that a Lua filter/action is registered before the first build and that Go-only apps still get a default registry. Preserve the existing site.block behaviour and the site.blocks binding.
<!-- SECTION:NOTES:END -->
