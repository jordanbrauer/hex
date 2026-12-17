---
id: TASK-202
title: >-
  repl/lua: add evaluator adapter, require("repl") UI hooks, and embedded script
  loader
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T02:13:00Z'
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
- [x] #1 hex/repl/lua adapts Lua/Teal/Fennel evaluation, completion, tabulation, modes and shared app Lua env to repl evaluator interfaces without putting Lua imports in repl core.
- [x] #2 require("repl") exposes keymap, command, hud and on lifecycle-event registration in the shared env; Lua callbacks can be stored/invoked safely, command descriptions/help integrate with colon command registry, HUD segments return markup strings, and UI errors surface cleanly.
- [x] #3 Embedded app/repl/*.{lua,tl,fnl} scripts load before UI start via fs.FS like config/templates; no script templates/generation is added; Go provider seam can register equivalent hooks; loaded hooks are scoped to REPL lifecycle.
- [x] #4 Shared-env policy documented/enforced by API shape: UI hooks can use app modules/models but only register UI affordances; no second business runtime; no direct model/provider imports in repl core.
- [x] #5 Black-box tests cover Lua/Teal/Fennel eval, completion/history seams, require("repl") keymap/command/hud/on, script loading from embedded fixture, callback errors, shutdown cleanup, and architecture boundaries; gofmt/vet/lua-check/lint/race pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add repl core keymap registry + registry removal/subscribe seams and wire keymaps/options into Model/Options.
2. Add repl/lua evaluator adapter over lua/repl (eval/console/complete/modes/history) with shared env, lazy Teal session, log capture, exit/reset seams; add lua/repl compatibility exports (Modes, TealErrorHint, Console.EvalTo).
3. Add repl/lua require("repl") module descriptor + embedded docs/stub + scoped Go/Lua hook bridge (keymap/command/hud/on) with safe callback invocation, error capture, lifecycle cleanup, event payload/context tables.
4. Add repl/lua embedded app/repl/*.{lua,tl,fnl} fs.FS loader with Teal stub session and lexical order; fixture scripts.
5. Add black-box tests for core keymaps/removal, adapter eval/completion/history/modes/tabulation, require("repl") hooks/commands/HUD/events/errors, script loader fixtures, scope cleanup/reload, architecture boundaries and stub drift; run gofmt/build/vet/race/arch/lua-check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/repl/lua adapter over lua/repl and shared *lua.Environment: Adapter.Evaluate/Reset/Completer/Modes/LoadHistory/SaveHistory, lazy persistent Teal session seeded from env type stubs, table tabulation via lua/repl, log+print capture into Result.Output, exit/incomplete/error handling with Teal hints; lua/repl gained clean compatibility exports Modes, TealErrorHint, Console.EvalTo. Added require("repl") descriptor module (NewModule, embedded module.md/docs/generated repl.d.tl) exposing only keymap/command/hud/on; callbacks stored as LFunction values invoked under Scope serialization + protected CallByParam, command descriptions wired into colon registry, HUD returns markup strings with inline errors, lifecycle events start/submit/mode.change/reset/shutdown payloads. Added Scope Go seam (Command/Keymap/HUD/On) and lifecycle cleanup: unregister commands/HUD/keymaps/hooks, unsubscribe hooks via new HookRegistry.Subscribe, uninstall require("repl") preload/cached module, never close env. Added LoadFS for embedded app/repl/*.{lua,tl,fnl} (or rooted FS), lexical order, Teal session with env stubs, script error path reporting. Core repl gained KeymapRegistry + Model keymap dispatch, CommandRegistry/HUDRegistry Unregister, HookRegistry.Subscribe, Options.CommandRegistry/Keymaps, exported Keymaps/RegisterKeymap. Updated lua/repl with Modes/TealErrorHint/Console.EvalTo compatibility exports. Tests: black-box repl and repl/lua tests cover eval/completion/history/tabulation/modes/errors, hooks/commands/HUD/events/registration errors, Go seam cleanup/reload/shared-env survival, embedded Lua/Teal/Fennel fixture loading, stub validation/drift, architecture boundaries. Also cleared pre-existing lint baseline findings so golangci-lint run ./... is 0 issues. Evidence: gofmt clean, go build ./..., go vet ./..., golangci-lint run ./... 0 issues, go test -race ./... all packages pass, go test -run '^TestArchitecture_' ./ passes, just man-check/fmt-check pass, go run ./cmd/hex gen lua leaves tracked *.d.tl unchanged (new repl/lua/repl.d.tl validated by stub_test against gen.RenderStub). just lua-check only flags new untracked repl.d.tl pre-commit; after commit it is clean. Reviewer round 2: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/repl/lua adapter, scoped require("repl") UI hook module + Go Scope seam, embedded app/repl script loader, core repl keymap registry and registry cleanup/subscribe seams, and lua/repl compatibility exports; added black-box tests/fixtures. Why: TASK-202 implements the Lua UI-hook and evaluator-adapter slice of ADR-0034/doc-14 while keeping hex/repl free of Lua/model/provider imports and scoping hooks to REPL lifecycle without closing the shared Lua env. Verification: gofmt clean, go build, go vet, golangci-lint 0 issues, full go test -race ./..., architecture tests, man-check/fmt-check, stub drift test; reviewer round 2 5/5 AC PASS, 0 blockers. Risks: TASK-203/204/205 remain out of scope (provider lifecycle/scaffold, browser panel/provider segments, docs/manpages + framework catalogue entry/manpage for require("repl")); loader walks inherited FS root when no app/repl dir is present.
<!-- SECTION:FINAL_SUMMARY:END -->
