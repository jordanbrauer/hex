---
id: TASK-201
title: 'repl: create embeddable Bubble Tea component and standalone runner'
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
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
- [ ] #1 repl.New returns an embeddable tea.Model/component with Init/Update/View, focus/blur, window-size handling, compact transcript/prompt/input mode, and configurable evaluator/layout/hooks/HUD; host apps can compose it alongside hex/tui components.
- [ ] #2 Standalone repl.Run/provider runner wraps the component with compact default and keybinding-toggled full-screen markup layout/HUD; default layout uses extended tui/markup and HUD is hidden in compact mode.
- [ ] #3 REPL-specific component code moves from tui/components/repl into hex/repl; hex/tui remains generic (no Lua/model/REPL imports); core repl depends on evaluator/interface seams and tui/markup only.
- [ ] #4 Built-in colon command registry supports help/mode/env/reset/quit with descriptions/completion and an extension seam for Go/Lua commands; minimal HUD segments derive from interfaces/catalog metadata without DB polling or hardcoded package lookups.
- [ ] #5 Black-box tests cover component embedding/update/view, compact/full toggle, colon commands, HUD segments, focus/size, history/completion seams, and architecture boundaries; gofmt/vet/build/race/lint/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create hex/repl package/component model + evaluator/hook/command/HUD interfaces and compact renderer. 2. Move tui/components/repl-specific code and keep tui generic. 3. Add full layout using tui/markup + HUD/toggle + colon commands. 4. Add black-box tests/fixtures and architecture checks.
<!-- SECTION:PLAN:END -->
