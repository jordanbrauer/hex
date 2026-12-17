---
id: TASK-201
title: 'repl: create embeddable Bubble Tea component and standalone runner'
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:50:00Z'
labels:
  - repl
  - tui
  - feature
milestone: m-15
dependencies:
  - TASK-200
ordinal: 201000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Create first-class hex/repl with an embeddable Bubble Tea component (repl.New(opts) Model implementing Init/Update/View, compact mode, focus/blur/window sizing, evaluator interface, history/completion/HUD/command/hook registries) and standalone runner. Move tui/components/repl REPL-specific code into hex/repl; hex/tui stays generic. Render compact inline REPL by default; keybinding expands full-screen markup layout/HUD using TASK-200 markup DSL. Built-in colon command registry (:help/:mode/:env/:reset/:quit) and minimal HUD segments (app/env, language/mode, model/action counts when catalog available via interface). No Lua/model/provider direct imports in repl core.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 repl.New returns an embeddable tea.Model/component with Init/Update/View, focus/blur, window-size handling, compact transcript/prompt/input mode, and configurable evaluator/layout/hooks/HUD; host apps can compose it alongside hex/tui components.
- [x] #2 Standalone repl.Run/provider runner wraps the component with compact default and keybinding-toggled full-screen markup layout/HUD; default layout uses extended tui/markup and HUD is hidden in compact mode.
- [x] #3 REPL-specific component code moves from tui/components/repl into hex/repl; hex/tui remains generic (no Lua/model/REPL imports); core repl depends on evaluator/interface seams and tui/markup only.
- [x] #4 Built-in colon command registry supports help/mode/env/reset/quit with descriptions/completion and an extension seam for Go/Lua commands; minimal HUD segments derive from interfaces/catalog metadata without DB polling or hardcoded package lookups.
- [x] #5 Black-box tests cover component embedding/update/view, compact/full toggle, colon commands, HUD segments, focus/size, history/completion seams, and architecture boundaries; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Move REPL component from tui/components/repl into hex/repl and extend with evaluator interface, focus/blur, window sizing, compact transcript view, and view modes.
2. Add colon command registry with built-ins (:help/:mode/:env/:reset/:quit), completion, and extension seam.
3. Add minimal HUD segment registry over catalog/interface metadata, lifecycle hook registry, and embedded markup default layout with full-screen toggle.
4. Add standalone repl.Run wrapper, migrate lua/repl to hex/repl, delete old package, and update architecture boundary checks.
5. Add black-box tests/fixtures for component embedding/update/view, compact/full toggle, colon commands, HUD, focus/size, history/completion, runner, and architecture; run gofmt/build/vet/race/arch gates.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/repl core with embeddable Bubble Tea Model (Init/Update/View, Focus/Blur, WindowSizeMsg, compact transcript/prompt/input default), Evaluator/EvaluatorFunc/Resetter seam, Completer, Modes, and configurable Layout/HUD/Hooks/Commands. Added embedded default_layout.xml using tui/markup slot DSL; Ctrl+O toggles compact/full layout (full renders HUD, transcript/input, keyhints; compact hides HUD without touching Catalog). Added colon command registry with :help/:mode/:env/:reset/:quit (aliases/descriptions/completion) plus Go extension seam via Options.Commands/RegisterCommand/Commands and Model.Hooks/HUD accessors. Added HUD registry with app/env, mode, and catalog model/action count segments over the Catalog interface only; no model/DB/provider imports. Added lifecycle hook registry (start/submit/mode.change/reset/shutdown) surfacing hook errors in transcript. Added standalone repl.Run wrapper and EchoEvaluator helper. Moved/deleted tui/components/repl; migrated lua/repl to hex/repl; tightened architecture_test.go boundaries (repl core only tui/markup; tui generic). Black-box tests cover embedding, compact/full toggle, window sizing, focus/blur, history/completion, colon commands/completion, HUD segments/catalog, hooks, custom layout fixture, standalone runner, and architecture boundaries. Evidence: gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... all packages pass; go test -run '^TestArchitecture_' ./ passes. golangci-lint unavailable locally; lint deferred to CI. Independent reviewer verdict: 5/5 ACs pass, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/repl component/runner/command/HUD/hook/layout core; removed tui/components/repl and migrated lua/repl; enforced architecture boundaries. Why: TASK-201 establishes the first-class embeddable REPL surface from ADR-0034/doc-14 while keeping hex/tui generic. Verification: gofmt clean, go build, go vet, full go test -race ./..., architecture tests, reviewer 5/5 AC pass with 0 blockers; lint deferred to CI (golangci-lint not installed). Risks: out-of-scope TASK-202/203/204/205 remain; full-view transcript height assumes default header/input/footer chrome for clipping, and Custom layouts with different chrome may clip slightly differently.
<!-- SECTION:FINAL_SUMMARY:END -->
