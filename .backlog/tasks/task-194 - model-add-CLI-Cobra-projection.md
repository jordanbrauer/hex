---
id: TASK-194
title: 'model: add CLI Cobra projection'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - model
  - cli
  - feature
milestone: m-14
dependencies:
  - TASK-190
  - TASK-191
ordinal: 194000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the model CLI adapter: programmatically build Cobra command groups/commands for selected model actions using existing cli/Cobra and lua/plugin command-building conventions. Flags/args derive from model/action input metadata and httpx/cli tags; handlers invoke the same action dispatcher. Manual Cobra commands and Lua CLI plugins coexist.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A model CLI adapter builds Cobra command trees for enabled actions (default group/action names plus overrides) with flags/args from input metadata and clear usage/errors.
- [ ] #2 Commands invoke the same model action dispatcher (no duplicated validation/hooks/transactions) and format outputs/errors consistently.
- [ ] #3 Manual Cobra commands and .hex/command Lua plugins remain supported; model commands can be mounted in app/command/root.go using generated/registered wiring.
- [ ] #4 Tests cover command tree generation, flags/args, invocation, errors, action disable/rename, and coexistence; no path-specific or codegen-only assumptions.
- [ ] #5 Help/docs/manpages updated for new command surfaces; go build/vet/race/lint pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement model→Cobra command builder reusable by app commands. 2. Map action input fields/tags to flags/args and dispatcher calls. 3. Add provider/app wiring helper and tests. 4. Verify manual command/plugin coexistence. 5. Update CLI docs/manpages.
<!-- SECTION:PLAN:END -->
