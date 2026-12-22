---
id: TASK-265.4
title: 'projections: bind primitive read params and render Page[T] across surfaces'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.1
  - TASK-265.2
references:
  - model/http
  - model/openapi
  - model/lua
  - model/cli
  - model/mcp
  - repl/provider
documentation:
  - decision-35
parent_task_id: TASK-265
priority: high
type: feature
ordinal: 275000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update model projections to bind primitive index/show query parameters and render the new Page[T] result across HTTP/OpenAPI, Lua/REPL, CLI, and MCP without exposing Query[T].
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 HTTP/OpenAPI, Lua, CLI, and MCP index bind primitive limit/offset, allowlisted filter/sort, and include params; show accepts primitive include params; no surface accepts Query[T].
- [ ] #2 Index renders Page[T] consistently: HTTP and CLI JSON items/total/limit/offset, Lua/REPL page record, and MCP/OpenAPI Page schema; show returns the model record.
- [ ] #3 REPL model Lua module follows the same bindings/result shape; projection black-box tests updated and generated Teal stubs and manpages regenerated where affected.
<!-- AC:END -->
