---
id: TASK-71
title: 'wiki: GET /api/graph — link-graph adjacency endpoint'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 71000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Port ../wiki's GET /api/graph: a compact adjacency list of every entry and its resolved wikilinks, used by a client-side force-directed graph visualisation. The engine already computes Entry.Outgoing and Entry.Backlinks; only the endpoint is missing. Serve {"nodes":[{slug,title,section?}],"links":[{source,target}]} with recursion/case safe JSON, mounted by wiki/provider (and included in hex wiki build as a static file if cheap), no-cache. Tests: adjacency shape, dedupe, red links excluded, provider route mounted.
<!-- SECTION:DESCRIPTION:END -->
