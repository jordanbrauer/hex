---
id: TASK-206
title: 'repl: switch modes only via :mode command'
status: To Do
assignee: []
created_date: '2026-12-17T01:50:00Z'
updated_date: '2026-12-17T01:50:00Z'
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
- [ ] #1 hex/repl no longer exposes or handles Mode.Activator or backspace-to-default switching; typing t/l/f or any rune at an empty prompt always inserts input instead of changing mode.
- [ ] #2 :mode with no args reports current/available modes; :mode <fennel|teal|lua> switches with tl/fnl aliases and completion/help/env/HUD consistency; unknown mode errors list available modes.
- [ ] #3 lua/repl interactive mode setup no longer sets activators and preserves configured/--mode default, prompt/continuation styling, mode.change hook emission, and single-mode behavior.
- [ ] #4 Tests cover :mode switching/aliases/errors/completion, input runes not intercepted at empty prompt, removed backspace fallback, hooks/HUD updates, and lua/repl interactive mode setup.
- [ ] #5 gofmt/vet/build/race/arch pass; docs/help references updated in TASK-205.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Remove Mode.Activator and activator/backspace key handling from repl component. 2. Keep :mode current/list/switch with aliases/completion/help and update lua/repl mode construction. 3. Update tests/examples to use :mode instead of rune/backspace switching and verify input runes are never intercepted. 4. Run gates and update architecture/docs references as needed.
<!-- SECTION:PLAN:END -->
