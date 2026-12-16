---
id: TASK-101
title: 'model: expose selected model actions through hex/mcp'
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - mcp
  - model
  - feature
milestone: m-14
dependencies: []
ordinal: 101000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Replace the old Huma MCP bridge evaluation with the model-first MCP projection: register selected model actions from the cached model/action schema as tools on the existing hex/mcp server (mcp-go), executing the same Go action dispatcher directly. Support tool selection/visibility, schema metadata, errors, and coexistence with existing custom/site tools. No huma/mcp or external bridge dependency.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Selected model actions register as MCP tools on hex/mcp with input schemas derived from model/action metadata.
- [ ] #2 MCP tool calls execute the same Go action dispatcher directly, with consistent error propagation; no internal HTTP round trip or external MCP bridge.
- [ ] #3 Existing custom/site MCP tools/resources coexist and existing mcp tests remain green.
- [ ] #4 Black-box tests cover registration, schema, invocation, errors, and coexistence; provider/config docs are updated if needed.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Supersedes the former huma/mcp evaluation per ADR-0029/doc-13 and owner decision 2026-12-16: expose model actions directly through hex/mcp; do not add Huma or huma/mcp.
<!-- SECTION:NOTES:END -->
