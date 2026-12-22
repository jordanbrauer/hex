---
id: TASK-265.4
title: 'projections: bind primitive read params and render Page[T] across surfaces'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T19:08:00Z'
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
- [x] #1 HTTP/OpenAPI, Lua, CLI, and MCP index bind primitive limit/offset, allowlisted filter/sort, and include params; show accepts primitive include params; no surface accepts Query[T].
- [x] #2 Index renders Page[T] consistently: HTTP and CLI JSON items/total/limit/offset, Lua/REPL page record, and MCP/OpenAPI Page schema; show returns the model record.
- [x] #3 REPL model Lua module follows the same bindings/result shape; projection black-box tests updated and generated Teal stubs and manpages regenerated where affected.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Projection bindings now consume allowlisted filter/sort/include and limit/offset across HTTP/OpenAPI, Lua/REPL, CLI, MCP; index renders Page[T] consistently and show returns model record; CLI/Lua nil Page.Items normalized; docs synced and no ListQuery references remain.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: primitive index/show binding across HTTP/OpenAPI/Lua/CLI/MCP/REPL through query-tag allowlist and relation validation; consistent Page[T] rendering; nil page items normalized; projection tests and docs updated. Why: decision-35 surface contract without Query[T]. Verification: gofmt clean, go build, go vet, go test -race, just check, lua-check, man-check, git diff --check. Risks/follow-ups: sort schema enum not enumerated; template/example migration TASK-265.5.
<!-- SECTION:FINAL_SUMMARY:END -->
