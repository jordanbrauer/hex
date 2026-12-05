---
id: TASK-40
title: 'hex/mcp: MCP transport + provider (wraps mcp-go)'
status: In Progress
assignee: []
created_date: '2026-12-04T22:43:00Z'
updated_date: '2026-12-05T00:25:00Z'
labels:
  - feature
milestone: m-2
dependencies:
  - TASK-38
references:
  - docs/adr/0021-hex-mcp.md
ordinal: 40000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0021 (docs/adr/0021-hex-mcp.md, already landed). New top-level package wrapping mark3labs/mcp-go (NEW direct dependency — justified by the ADR; add to wrapped-libraries table): Server{Options{Name, Version=build default, StateLess=true, Path=/mcp, SniffClient opt-in}}, typed Tool/Resource registration helpers (annotations incl. readOnlyHint), Handler() http.Handler, MCP() escape hatch. mcp/provider binds *Server as "mcp" at Register; Boot mounts Handler on the hex/web echo instance with explicit GET/POST/DELETE routes; Configs() (mcp.toml/cue). Transport-only — consumers define tools. Mirrors hex/web (echo) and hex/ai (LLM) wrapper pattern. DEPENDS on TASK-38 (compression Flush fix — GET /mcp is SSE). Sequencing step 5.
<!-- SECTION:DESCRIPTION:END -->
