---
id: TASK-202
title: >-
  repl/lua: add evaluator adapter, require("repl") UI hooks, and embedded script
  loader
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
labels:
  - repl
  - lua
  - feature
milestone: m-15
dependencies:
  - TASK-201
ordinal: 202000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add hex/repl/lua adapter: wrap existing Lua/Teal/Fennel evaluation/session/completion/tabulation behind the repl evaluator interface; install namespaced require("repl") UI module in shared app Lua env with keymap/command/hud/on APIs; load app/repl/*.{lua,tl,fnl} from embedded fs.FS like configs/templates (no script generation), plus Go provider hook seam. Hooks run in trusted shared app env, call app modules/models, register UI affordances only; errors surface in REPL, callbacks must be fast/non-blocking (async seam future).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/repl/lua adapts Lua/Teal/Fennel evaluation, completion, tabulation, modes and shared app Lua env to repl evaluator interfaces without putting Lua imports in repl core.
- [ ] #2 require("repl") exposes keymap, command, hud and on lifecycle-event registration in the shared env; Lua callbacks can be stored/invoked safely, command descriptions/help integrate with colon command registry, HUD segments return markup strings, and UI errors surface cleanly.
- [ ] #3 Embedded app/repl/*.{lua,tl,fnl} scripts load before UI start via fs.FS like config/templates; no script templates/generation is added; Go provider seam can register equivalent hooks; loaded hooks are scoped to REPL lifecycle.
- [ ] #4 Shared-env policy documented/enforced by API shape: UI hooks can use app modules/models but only register UI affordances; no second business runtime; no direct model/provider imports in repl core.
- [ ] #5 Black-box tests cover Lua/Teal/Fennel eval, completion/history seams, require("repl") keymap/command/hud/on, script loading from embedded fixture, callback errors, shutdown cleanup, and architecture boundaries; gofmt/vet/lua-check/lint/race pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add repl/lua evaluator adapter over lua/repl + lua env. 2. Build require("repl") module with raw Lua callback registry and UI hook bridges. 3. Add embedded app/repl script loader + Go seam. 4. Add fixtures/tests for eval, hooks/events/HUD/commands/errors and architecture/lua-check.
<!-- SECTION:PLAN:END -->
