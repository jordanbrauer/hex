---
id: TASK-46
title: 'hex/wiki: MCP tools via hex/mcp'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:55:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies:
  - TASK-43
ordinal: 46000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022. Register read-only tools on the "mcp" binding when present (soft dependency — no MCP server, no tools): search_wiki (query + limit → hex/search hits), get_entry (slug → title/plaintext/frontmatter), list_sections / list_tags. All readOnlyHint-annotated per ADR-0021. Transport and mounting stay in hex/mcp; this task is tool definitions only. Depends on TASK-43.
<!-- SECTION:DESCRIPTION:END -->
