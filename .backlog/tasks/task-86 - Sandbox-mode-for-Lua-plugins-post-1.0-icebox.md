---
id: TASK-86
title: Sandbox mode for Lua plugins (post-1.0, icebox)
status: To Do
assignee: []
created_date: '2026-12-06T20:01:00Z'
labels:
  - icebox
  - security
  - lua
milestone: m-1
dependencies: []
ordinal: 86000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from decision-6 (accepted 2026-12-06). Design an opt-in restricted `hex/lua` environment for `.hex/command/` plugins: no os/io stdlib by default, per-plugin module capabilities declared in config, and per-plugin restriction of Go bindings (the dominant surface — stdlib sandboxing alone is not a boundary). Default stays unsandboxed/trusted-repo-local until this ships. Tripwire: nothing may load non-repo-local Lua (third-party generators, config publish, remote plugins) before this lands.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Sandbox is opt-in; default plugin execution is unchanged.
- [ ] #2 os/io unavailable unless a plugin declares the capability.
- [ ] #3 Go module bindings are restricted per plugin, not just the Lua stdlib.
- [ ] #4 Docs (lua/plugin, SECURITY.md, decision-6) state the boundary honestly, including what it cannot contain.
<!-- AC:END -->
