---
id: TASK-101
title: Evaluate Huma MCP bridge vs hex/mcp
status: To Do
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T21:13:00Z'
labels:
  - mcp
  - needs-decision
  - icebox
milestone: m-7
dependencies: []
ordinal: 101000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-17 open item: huma/mcp (v2.41+) turns selected Huma operations into MCP tools and executes them through the API (REST→MCP bridge, header forwarding, auth challenge support). hex/mcp already exposes a general MCP surface (site content/search/graph tools, custom tools, streamable HTTP via mcp-go). Decide: (a) run both (two servers/toolsets), (b) bridge an OpenAPI document into hex/mcp tools so one MCP server carries REST-derived + custom tools, (c) defer. Gate: after TASK-98 (echo v5) and TASK-99 (hex/api). Output is a decision record, not production code, unless accepted.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Spike or prototype shows what huma/mcp exposes and how it executes tools (internal HTTP, auth forwarding) with concrete evidence.
- [ ] #2 Comparison against hex/mcp covers tool naming, transports, auth, non-REST tools, and operational cost.
- [ ] #3 A decision records run-both vs bridge vs defer; no production dependency is added before that decision.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Related design context: decision-28. Current recorded stance remains hex/mcp stays; evaluate whether operation catalog feeds hex/mcp rather than assuming huma/mcp replaces it.

Superseded direction per ADR-0029/doc-13: do not add huma/mcp; expose selected model actions directly through hex/mcp on the same action dispatcher, alongside existing custom/site tools. Re-evaluate/close when the model MCP adapter lands.
<!-- SECTION:NOTES:END -->
