---
id: TASK-57
title: 'hex wiki serve: --mcp flag to expose the MCP tools'
status: To Do
assignee: []
created_date: '2026-12-05T16:42:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 57000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
wiki/provider registers search_wiki/get_entry/list_sections/list_tags when an mcp.Server is bound (TASK-46), but the serve command boots no mcp provider — so the CLI-served site has no /mcp endpoint. Add a --mcp flag that registers mcp/provider (plus its config source) in the serve kernel; print the endpoint in the startup log when enabled.
<!-- SECTION:DESCRIPTION:END -->
