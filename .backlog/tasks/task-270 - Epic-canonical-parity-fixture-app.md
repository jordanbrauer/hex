---
id: TASK-270
title: 'Epic: canonical parity fixture app'
status: To Do
assignee: []
created_date: '2026-12-22T02:50:00Z'
labels: []
milestone: m-25
dependencies: []
documentation:
  - doc-18
priority: high
type: feature
ordinal: 270000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for one canonical fixture app that exercises the typical hex path end to end without external services: migrations, data, CRUD, auth/session, validation/policy, cache, disk, queue, cron, events, config, CLI/REPL, model HTTP/OpenAPI/Lua/CLI/MCP, and browser smoke.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Fixture app builds, migrates, seeds, starts, and passes unit, HTTP, and browser acceptance tests with no external services.
- [ ] #2 Fixture app exercises every in-scope parity slice and closes only under just check.
<!-- AC:END -->
