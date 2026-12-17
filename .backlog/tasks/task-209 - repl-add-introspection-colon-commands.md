---
id: TASK-209
title: 'repl: add introspection colon commands'
status: Done
assignee: []
created_date: '2026-12-17T03:47:00Z'
updated_date: '2026-12-17T04:00:00Z'
labels:
  - repl
  - tui
  - feature
milestone: m-15
dependencies: []
ordinal: 209000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add read-only debugging/introspection colon commands to hex/repl using existing cached registries/interfaces: :models [model] (list models/tables/collections/action counts and detail actions from merged ModelCatalog/BrowserRegistry metadata with argument completion), :hud (list HUD segments with name/align/order/update-mode), :keys (alias :keymaps; list built-in controls and registered keymaps), :hooks (lifecycle events and subscriber counts), and extend :env with view/panel state. Core repl must stay free of model/Lua/provider/transport imports; expose read-only snapshots through CommandContext/registry APIs, no DB polling, deterministic output/completion, concurrency-safe. Update REPL reference docs and black-box tests.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 :models [model] lists cached model metadata (name/table/collection/action counts) from merged catalog/BrowserRegistry and details one model/actions with completions; unknown/empty cases are clear, deterministic, and perform no DB access.
- [x] #2 :hud lists HUD segments deterministically with name/align/order/update mode including built-ins and provider/Lua contributions; :keys (alias :keymaps) lists built-in controls and registered keymap keys; :hooks lists lifecycle/custom hook events with subscriber counts via read-only HookRegistry introspection.
- [x] #3 :env includes current view mode (compact/full) and panel state (closed/open) alongside app/env/mode/catalog metadata; :help lists all new commands and argument completions/usage work.
- [x] #4 Core hex/repl remains free of direct model/Lua/provider/transport imports; snapshots are copied under locks so concurrent registration/rendering/commands are race-free; no command mutates registries/session state except existing behavior.
- [x] #5 Black-box tests cover all commands, detail/completion/errors, HUD/keys/hooks, env view/panel, concurrency, and architecture; docs/wiki REPL reference updated; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add read-only introspection snapshots (HookRegistry.EventCounts, CommandContext view/panel/models/HUD/keymaps/hooks fields) and lock CommandRegistry.
2. Register built-in :models, :hud, :keys/:keymaps, :hooks commands with deterministic output, usage, and :models completion; extend :env with view/panel.
3. Wire Model.commandContext snapshots under registry locks; verify provider ComponentOptions shares registries.
4. Update REPL reference/guide docs and add black-box tests for listings, details, completions/errors, HUD/keys/hooks, env, concurrency, architecture, and provider context.
5. Run gofmt/build/vet/race/arch/lint/docs checks, independent review, finalize ticket, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented read-only REPL introspection in hex/repl. CommandContext now carries lock-copied snapshots (merged Models from ModelCatalog+BrowserRegistry, HUDSegments, KeymapKeys, HookEvents, ViewMode, PanelOpen). Added HookRegistry.EventCounts read-only concurrency-safe introspection (canonical lifecycle order + lexical custom events) and made CommandRegistry concurrency-safe with reserved built-in names/aliases. Built-in commands: :models [model] (list/detail/empty/unknown/counts-only + model arg completion, no DB/model imports), :hud (deterministic metadata without invoking Render), :keys alias :keymaps (built-in controls with descriptions + sorted registered keymaps), :hooks (lifecycle/custom subscriber counts), :env now reports view compact/full and panel closed/open, :help lists all. Provider ComponentOptions shares registries so provider/Lua contributions appear in commands. Updated docs/wiki REPL reference, Lua hooks reference, REPL guides, and Lua stub/docs examples (built-in names now reserved so stale 'models' examples renamed). Added black-box core/provider/Lua tests for listings, detail, completions/errors, HUD/keys/hooks, env view/panel, read-only snapshots, concurrency, architecture boundaries, and built-in reservation. Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./... all packages pass; go test -run '^TestArchitecture_' ./... pass; golangci-lint run ./... 0 issues; just docs-site pass; go test ./site/... ./content/... ./view/... pass; Teal stub test validates repl/lua/repl.d.tl.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added :models/:hud/:keys(:keymaps)/:hooks built-ins and extended :env/:help; added CommandContext introspection snapshots, HookRegistry.EventCounts, CommandRegistry locking/reserved built-in names, provider/Lua tests, docs and updated Teal stub docs. Why: gives read-only debugging/introspection without DB polling or core model/Lua/provider imports. Verification: gofmt/build/vet/race/arch/lint/docs-site/site+content+view/stub tests pass. Risks: built-in command names are now reserved (pre-Boot scripts using them fail clearly instead of shadowing); built-in :models/:hud/:keys/:hooks are read-only snapshots and do not mutate session state.
<!-- SECTION:FINAL_SUMMARY:END -->
