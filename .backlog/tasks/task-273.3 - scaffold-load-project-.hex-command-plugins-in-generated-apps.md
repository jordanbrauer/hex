---
id: TASK-273.3
title: 'scaffold: load project .hex/command plugins in generated apps'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - lua
  - scaffolder
milestone: m-26
dependencies:
  - TASK-273.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/infrastructure/embedfs/templates/init
  - lua/plugin
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-273
priority: high
type: feature
ordinal: 295000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Generated apps currently mount no project command plugins, and lua/plugin runtime creates a fresh Lua environment per invocation. Add an app-runtime loader so project .hex/command plugins execute with app bindings, without loading user CLI command plugins or generators. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Generated app command trees auto-load project-root .hex/command plugins after bootstrap via the shared root resolver; plugin scripts can use the app Lua runtime/bindings (via shared app environment or explicit WithModule wiring) and reject generators/user-root commands.
- [ ] #2 The lua/plugin executor supports the app-runtime seam without duplicating Lua environments; tests prove an app plugin sees app-provided bindings and not CLI-only globals/modules.
- [ ] #3 Behavior for apps scaffolded with --repl=false is explicit and tested: either a minimal Lua runtime hosts project command plugins or plugin loading is disabled with a documented warning; no panic/compile failure.
- [ ] #4 Malformed app project plugins warn/skip without breaking the app command tree; generated app tests compile/run and prove plugin loading is opt-in via project .hex/command only.
<!-- AC:END -->
