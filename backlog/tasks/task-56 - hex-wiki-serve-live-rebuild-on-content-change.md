---
id: TASK-56
title: 'hex wiki serve: live rebuild on content change'
status: To Do
assignee: []
created_date: '2026-12-05T16:42:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 56000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Authoring UX gap: serve builds the site once at boot; any content edit requires a restart. Add a watcher (poll mtimes every ~500ms is fine for v1 — no fsnotify dependency needed) that rebuilds wiki.Site + render.Renderer on change and atomically swaps them behind an accessor, with routes reading through the accessor. Keep it opt-in-able so production usage is unchanged (default on with --dev). Document the debounce behavior in long.md.
<!-- SECTION:DESCRIPTION:END -->
