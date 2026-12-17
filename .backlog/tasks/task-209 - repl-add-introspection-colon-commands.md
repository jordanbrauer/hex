---
id: TASK-209
title: 'repl: add introspection colon commands'
status: To Do
assignee: []
created_date: '2026-12-17T03:47:00Z'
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
- [ ] #1 :models [model] lists cached model metadata (name/table/collection/action counts) from merged catalog/BrowserRegistry and details one model/actions with completions; unknown/empty cases are clear, deterministic, and perform no DB access.
- [ ] #2 :hud lists HUD segments deterministically with name/align/order/update mode including built-ins and provider/Lua contributions; :keys (alias :keymaps) lists built-in controls and registered keymap keys; :hooks lists lifecycle/custom hook events with subscriber counts via read-only HookRegistry introspection.
- [ ] #3 :env includes current view mode (compact/full) and panel state (closed/open) alongside app/env/mode/catalog metadata; :help lists all new commands and argument completions/usage work.
- [ ] #4 Core hex/repl remains free of direct model/Lua/provider/transport imports; snapshots are copied under locks so concurrent registration/rendering/commands are race-free; no command mutates registries/session state except existing behavior.
- [ ] #5 Black-box tests cover all commands, detail/completion/errors, HUD/keys/hooks, env view/panel, concurrency, and architecture; docs/wiki REPL reference updated; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend core command context/registries with read-only introspection snapshots (browser/catalog metadata, HUD segments, keymap keys/built-ins, hook event counts, view/panel state). 2. Register built-in :models, :hud, :keys/:keymaps, :hooks commands with deterministic output, usage/help/completions, and error handling; extend :env with view/panel. 3. Wire component/provider context population without core model/Lua/provider imports or side effects. 4. Update docs/wiki REPL reference and add black-box tests/fixtures for listings, detail/completion/errors, HUD/keys/hooks, env, concurrency, architecture. 5. Run gofmt/vet/build/race/arch/lint/docs checks and review.
<!-- SECTION:PLAN:END -->
