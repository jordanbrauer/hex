---
id: TASK-270.1
title: 'examples: build canonical typical-app parity fixture app'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T21:37:00Z'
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
- [x] #1 Fixture app builds, migrates, seeds, starts, and passes unit, HTTP, and browser acceptance tests with no external services.
- [x] #2 Each in-scope parity slice has an end-to-end assertion in the fixture app; just check passes.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added examples/parity canonical fixture app covering migrations/factories/seed, CRUD filters/sort/pagination/relations, validation/policy, session auth+CSRF, cache, disk, queue, cron, events, config layering+prefix reads, rate limiting, CLI/Lua/REPL/HTTP/OpenAPI/MCP projections, browser smoke, and hextest helpers.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: nested examples/parity module, README, tests, browser smoke, go.mod/sum. Why: TASK-270.1 canonical fixture. Verification: gofmt clean, go build, go vet, go test -race, just examples, just check, git diff --check, browser test under HEX_REQUIRE_BROWSER=1. Risks/follow-ups: CI browser job does not explicitly run parity; a few delete/relation edges untested; doc-18 matrix owned by TASK-271.1.
<!-- SECTION:FINAL_SUMMARY:END -->
