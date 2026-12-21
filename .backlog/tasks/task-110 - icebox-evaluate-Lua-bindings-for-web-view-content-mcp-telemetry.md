---
id: TASK-110
title: 'icebox: evaluate Lua bindings for web/view/content/mcp/telemetry'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-21T19:54:00Z'
labels:
  - lua
  - icebox
  - needs-decision
milestone: m-24
dependencies: []
references:
  - decision-31
ordinal: 110000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity" catch-all. These packages have Go providers but their Lua surface is questionable: web (server lifecycle vs script control), view (template rendering from Lua?), content (loader vs site engine already exposes pages), mcp (server/tool registration; TASK-101 model-action MCP adapter shapes the story), telemetry (tracing/metrics from scripts?). One assessment ticket: for each, decide ship/never/needs-demand with a one-paragraph rationale, and split concrete tickets for the ones worth doing. Do not build bindings under this ticket.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each package has a documented ship/never/needs-demand decision with rationale.
- [ ] #2 Any ship decision is split into its own implementation ticket.
- [ ] #3 No code changes beyond the decision record.
<!-- AC:END -->
