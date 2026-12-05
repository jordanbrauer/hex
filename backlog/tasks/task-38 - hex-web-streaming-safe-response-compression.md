---
id: TASK-38
title: 'hex/web: streaming-safe response compression'
status: In Progress
assignee: []
created_date: '2026-12-04T22:43:00Z'
updated_date: '2026-12-05T00:17:00Z'
labels:
  - bug
  - web
milestone: m-2
dependencies: []
references:
  - docs/adr/0018-hex-web-static-and-compression.md
ordinal: 38000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0018 §2 (docs/adr/0018-hex-web-static-and-compression.md, already landed). Current compression pre-sets Content-Encoding before the handler runs (error responses advertise br/gzip with plaintext bodies → corrupt) and does not forward Flush (SSE/streaming endpoints buffer). Rewrite: commit encoding header only on first body byte after handler status is known; pass Flush+Hijack through; skip small bodies and text/event-stream; set Vary: Accept-Encoding; pool writers; respect HEAD/204/304. Document the header-commit rule in web middleware docs. Blocks hex/mcp (GET /mcp is SSE). Sequencing step 1.
<!-- SECTION:DESCRIPTION:END -->
