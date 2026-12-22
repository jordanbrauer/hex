---
id: TASK-270.1
title: 'examples: build canonical typical-app parity fixture app'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies:
  - TASK-265.4
  - TASK-265.5
  - TASK-265.7
  - TASK-267.1
  - TASK-267.2
  - TASK-268.1
  - TASK-269.1
references:
  - examples
documentation:
  - doc-18
  - decision-35
parent_task_id: TASK-270
priority: high
type: feature
ordinal: 285000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build one canonical fixture app under examples/ or an acceptance suite that exercises the typical hex path end to end without external services: migrations and seed/factory data, CRUD filters/sort/pagination/relations, validation and policy, session auth, CSRF, cache, local disk, queued job, cron, events, config layering, CLI/REPL, model HTTP/OpenAPI/Lua/CLI/MCP projections, and browser smoke.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Fixture app builds, migrates, seeds, starts, and passes unit, HTTP, and browser acceptance tests with no external services.
- [ ] #2 Each in-scope parity slice has an end-to-end assertion in the fixture app; just check passes.
<!-- AC:END -->
