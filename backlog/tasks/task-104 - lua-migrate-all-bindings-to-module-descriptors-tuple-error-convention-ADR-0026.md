---
id: TASK-104
title: >-
  lua: migrate all bindings to module descriptors (tuple error convention,
  ADR-0026)
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T01:19:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
ordinal: 104000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-18 items 1/4/5. Port the remaining eight binding packages (env, log, events, queue, config, db, ai/agent, site) to the Cobra-shaped `New(bindings) *lua.Module` descriptor from the foundation ticket, replacing hand-written `Bindings`/`Loader`/`TypeStub` triples with the descriptor + generated stubs.

Normalise semantics: every function returns the `(value, err)` tuple (`nil, message` on error; multi-values become a table). This intentionally breaks `cache.get`'s 3-tuple, `db`'s `RaiseError`, and any bare-error returns — document the migration in the ticket notes and an ADR (0026) that supersedes ADR-0007's "no bindings" claim. Decide and apply the `agent` → `ai` module naming (alias or rename) and model `site` as an installer module (block, later filter/action from decision-14) instead of a special case. Keep per-provider registration (`module.Install(env)` in Register, soft no-op without a shared lua env).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All eight packages expose New(bindings) *lua.Module; no hand-written Loader/TypeStub triples or duplicate luaToGo remain.
- [ ] #2 Lua-visible error handling is uniformly (value, err); multi-values are tables; the migration table (old → new) is in the ticket notes.
- [ ] #3 ai module naming decided and applied; site modelled as an installer module with its current block API.
- [ ] #4 Providers still install modules in Register and no-op cleanly when no shared lua environment is bound.
- [ ] #5 ADR-0026 records the design and supersedes ADR-0007; AGENTS/add-hex-package guidance updated; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Naming decided 2026-12-06: rename the Lua module from `agent` to `ai` to match the package, no compatibility alias (pre-1.0); include a migration line in the ADR/notes. site/lua keeps its current `block` surface under the new module shape; decision-14 filter/action lands via TASK-111 (Go) + TASK-112 (Lua bridge).
<!-- SECTION:NOTES:END -->
