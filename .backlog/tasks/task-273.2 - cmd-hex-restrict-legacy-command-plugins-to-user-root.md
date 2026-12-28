---
id: TASK-273.2
title: 'cmd/hex: restrict legacy command plugins to user root'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - lua
  - scaffolder
milestone: m-26
dependencies:
  - TASK-273.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/app/command/root.go
  - lua/plugin
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-273
priority: high
type: feature
ordinal: 294000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The hex CLI must stop loading project .hex/command plugins and keep the legacy command surface only in <UserConfigDir>/hex/command. Discovery should warn/skip malformed plugins without blocking valid ones. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The hex CLI discovers and executes command plugins only under <UserConfigDir>/hex/command; project .hex/command is ignored; a user-root plugin is actually loaded/executed with the existing CLI runtime globals.
- [ ] #2 Malformed user command plugins warn and are skipped per plugin while valid plugins in the same root still load; no single bad plugin or manifest aborts all discovery; tests cover mixed valid/malformed fixtures and project ignore.
- [ ] #3 Existing root/plugin tests and help text expectations are updated for user-root only; missing user root remains a no-op and built-in commands are unaffected.
- [ ] #4 CLI package docs/help mention the temporary user-root command surface and point to migration guidance; manpage regeneration handled by the docs child.
<!-- AC:END -->
