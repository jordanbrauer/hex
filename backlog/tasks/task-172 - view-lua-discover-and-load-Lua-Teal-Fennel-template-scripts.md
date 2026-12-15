---
id: TASK-172
title: 'view/lua: discover and load Lua/Teal/Fennel template scripts'
status: To Do
assignee: []
created_date: '2026-12-15T17:15:00Z'
labels:
  - lua
  - view
  - feature
milestone: m-12
dependencies:
  - TASK-171
type: feature
ordinal: 172000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the optional hex/view/lua loader for arbitrary .lua, .tl and .fnl files under the view/theme FS. Scripts in one directory share an environment, execute once at engine build/reload before template parsing, and expose top-level globals: functions to FuncMap and values to map data; local stays private. No special data filename and no export table.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Any .lua, .tl or .fnl under the template root is discovered; no special filename or return export table is required.
- [ ] #2 Same-directory scripts share a scope environment and can call each other; parent scopes are inherited; local definitions stay private; stdlib/internal globals are excluded.
- [ ] #3 Top-level global functions become template funcs and non-function globals become root map data defaults; same-scope duplicate globals are load errors.
- [ ] #4 Teal/Fennel scripts compile through hex/lua before execution; scripts load once before templates parse; errors identify the script path.
- [ ] #5 Tests cover .lua/.tl/.fnl discovery, shared env, inheritance, shadowing, duplicate errors, local privacy and gotmpl rendering; no component registry is introduced.
<!-- AC:END -->
