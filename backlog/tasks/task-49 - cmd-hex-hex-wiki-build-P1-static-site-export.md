---
id: TASK-49
title: 'cmd/hex: hex wiki build (P1, static site export)'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:55:00Z'
labels:
  - feature
  - wiki
  - cli
milestone: m-3
dependencies:
  - TASK-48
ordinal: 49000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022 P1: hex wiki build [dir] renders the whole Site through the theme to a static output tree (default dist/ or site/): one HTML file per page/section route, hashed assets copied, search-index.json emitted, no server required. Reuses the provider's render path so serve and build cannot drift. Deferred-from-P0 acceptable if scope balloons (decision-7 records build as P1). Depends on TASK-48 (serve) proving the render path.
<!-- SECTION:DESCRIPTION:END -->
