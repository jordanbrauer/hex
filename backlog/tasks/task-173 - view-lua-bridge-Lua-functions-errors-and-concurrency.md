---
id: TASK-173
title: 'view/lua: bridge Lua functions, errors and concurrency'
status: To Do
assignee: []
created_date: '2026-12-15T17:15:00Z'
labels:
  - lua
  - view
  - feature
milestone: m-12
dependencies:
  - TASK-172
type: feature
ordinal: 173000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete the Lua template script runtime after discovery: wrap Lua function globals into Go template funcs with hex/lua/conv argument and return conversion, (value, err) handling, SafeHTML/template.HTML support, error propagation, compiled-script caching, and per-scope state pooling for concurrent renders.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Lua function globals are callable from templates with Go/Lua conversion through hex/lua/conv and documented (value, err) semantics.
- [ ] #2 Errors identify the script and Lua function; values can return trusted HTML through SafeHTML without bypassing normal escaping.
- [ ] #3 Scripts are cached after load; Lua states are pooled/made safe for concurrent renders; no per-render script execution.
- [ ] #4 Tests cover arguments, table returns, errors, trusted HTML, concurrency/race and state reuse.
- [ ] #5 gofmt, vet, build, race tests and lint pass.
<!-- AC:END -->
