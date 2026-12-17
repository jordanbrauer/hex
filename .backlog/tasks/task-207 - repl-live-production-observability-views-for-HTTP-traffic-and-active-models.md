---
id: TASK-207
title: 'repl: live production observability views for HTTP traffic and active models'
status: To Do
assignee: []
created_date: '2026-12-17T02:14:00Z'
labels:
  - icebox
  - repl
  - tui
  - observability
dependencies: []
ordinal: 207000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future REPL/TUI idea (post-m-15 vertical slice): full-screen REPL views that can observe live framework activity in a running app/pod — active HTTP router traffic/requests, active models/actions, and potentially jobs/events/queues — for production incident inspection and management. Must be opt-in and safe for production (no per-keystroke DB polling, clear exposure/authorization boundaries, bounded buffers/streams, provider/interface-driven data sources rather than hardcoded imports). Tracked only; do not implement as part of m-15.
<!-- SECTION:DESCRIPTION:END -->
