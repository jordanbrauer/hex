---
id: TASK-73
title: 'wiki/provider: themed 500 page'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 73000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The provider renders a themed 404 but panics/5xx fall through to echo's default. Add a 500 path: render a "500" template when present in the theme, wrapped in the same view model, registered as echo's HTTPErrorHandler for 5xx (and a recover→500 path that still names the request id). Theme without a 500 template falls back to the default handler. Tests: error route returns themed 500 with the template; missing template falls back.
<!-- SECTION:DESCRIPTION:END -->
