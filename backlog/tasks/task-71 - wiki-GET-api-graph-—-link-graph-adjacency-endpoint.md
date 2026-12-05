---
id: TASK-71
title: 'wiki: GET /api/graph — link-graph adjacency endpoint'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:28:00Z'
labels:
  - feature
  - wiki
  - site
milestone: m-3
dependencies: []
ordinal: 71000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
WIKI-FEATURE (not framework; nothing in hex/web): emit a graph adjacency artifact — hex wiki build writes graph.json ({nodes,links} from Entry.Outgoing/Backlinks) alongside search-index.json, and the docs frontend loads it for the force-directed visualisation. Optional follow-up: an equivalent route in wiki/provider for served sites. Tests cover artifact shape/dedupe and that red links are excluded.
<!-- SECTION:DESCRIPTION:END -->
