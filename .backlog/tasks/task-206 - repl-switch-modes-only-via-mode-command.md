---
id: TASK-206
title: 'repl: switch modes only via :mode command'
status: Done
assignee: []
created_date: '2026-12-17T01:50:00Z'
updated_date: '2026-12-17T01:58:00Z'
labels:
  - repl
  - tui
  - ux
milestone: m-15
dependencies:
  - TASK-201
ordinal: 206000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
TASK-201 added :mode <name> to the colon command registry, but the old activator-rune UX remains (typing t/l/f at an empty prompt switches modes, and backspace returns to default). Remove activator/backspace mode switching from hex/repl and lua/repl so typing code is never intercepted; make :mode <fennel|teal|lua> (with fnl/tl aliases) the explicit switch path. Preserve configured/--mode default, mode.change hooks, prompt/continuation styling, and single-mode behavior.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/repl no longer exposes or handles Mode.Activator or backspace-to-default switching; typing t/l/f or any rune at an empty prompt always inserts input instead of changing mode.
- [x] #2 :mode with no args reports current/available modes; :mode <fennel|teal|lua> switches with tl/fnl aliases and completion/help/env/HUD consistency; unknown mode errors list available modes.
- [x] #3 lua/repl interactive mode setup no longer sets activators and preserves configured/--mode default, prompt/continuation styling, mode.change hook emission, and single-mode behavior.
- [x] #4 Tests cover :mode switching/aliases/errors/completion, input runes not intercepted at empty prompt, removed backspace fallback, hooks/HUD updates, and lua/repl interactive mode setup.
- [x] #5 gofmt/vet/build/race/arch pass; docs/help references updated in TASK-205.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Remove Mode.Activator and activator/backspace key handling from hex/repl while preserving prompt/continuation/hook/single-mode behavior.
2. Make :mode current/list/switch support mode aliases (tl/fnl) with completion/help/env/HUD consistency and error listing available modes.
3. Update lua/repl interactive mode setup to stop setting activators, add aliases, preserve --mode default/prompt styling, and update tests including interactive mode setup.
4. Run gofmt/build/vet/race/arch gates, complete AC evidence, independent review, and single commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Removed repl.Mode.Activator, activator map, and rune/backspace mode-switching key handling so every typed rune and backspace flows to the text input. Added Mode.Aliases, alias-aware :mode resolution/completion (tl/fnl), canonical :mode/:env/HUD reporting, and unknown-mode available-list errors. Updated lua/repl interactive setup to remove activators, add tl/fnl aliases, preserve default/prompt/continuation/color behavior, restore the lipgloss profile after interactive runs, and forward tea.ProgramOption for black-box interactive tests. Added tests for runes at empty prompt, backspace behavior, :mode switching/aliases/errors/completion/help env/HUD consistency, hooks, single-mode, and lua/repl interactive defaults/mode switches/typed runes. Evidence: gofmt -l . empty; go build ./...; go vet ./...; go test -race ./... passed; go test -run '^TestArchitecture_' ./ passed. Independent review round 1 found vacuous HUD assertions; fixed with HUD-only mode probe. Round 2 confirmed HUD fix and flagged a narrow vacuous :env assertion; fixed by moving the mode test to compact view. Lint deferred to CI (golangci-lint not installed). Docs/help references remain TASK-205 scope.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: removed REPL activator-rune and backspace-to-default mode switching; added Mode.Aliases and alias-aware :mode completion/resolution; updated lua/repl interactive mode setup and tests. Why: typed input is never intercepted and :mode <fennel|teal|lua> with tl/fnl aliases is the sole mode-switch path, preserving defaults, prompts, hooks, and single-mode behavior. Verification: gofmt clean, go build, go vet, full go test -race ./..., architecture tests; reviewer findings resolved (2 rounds), lint deferred to CI. Risks: stale user docs still mention activators until TASK-205 lands.
<!-- SECTION:FINAL_SUMMARY:END -->
