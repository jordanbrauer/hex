---
id: TASK-47
title: 'hex/wiki/lua: scriptable :::block handlers'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:57:00Z'
labels:
  - feature
  - wiki
  - lua
milestone: m-3
dependencies:
  - TASK-43
ordinal: 47000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022, porting the best idea from the obsolete zine/docs/hex-module.md: :::name … ::: fenced blocks in markdown dispatch to Lua handlers registered in a shared hex/lua environment (block emits HTML via a render API; filter handlers transform content). goldmark Extender in hex/wiki consuming the lua Environment from the container; scripts loaded from an app-supplied fs.FS at Boot. Sandboxing posture per decision-6/TASK-28. Depends on TASK-43.
<!-- SECTION:DESCRIPTION:END -->
