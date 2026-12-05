---
id: TASK-73
title: 'wiki/provider: themed 500 page'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:28:00Z'
labels:
  - feature
  - wiki
  - sitet
milestone: m-3
dependencies: []
ordinal: 73000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
WIKI-PROVIDER (not hex/web, not a framework primitive): render a theme "500" template for 5xx responses on served wiki sites — HTTPErrorHandler for 5xx plus the recover→500 path, falling back to echo's default when the theme has no 500 template. Tests: themed 500 renders; missing template falls back.
<!-- SECTION:DESCRIPTION:END -->
