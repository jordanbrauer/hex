---
id: TASK-249
title: 'ci: fix preview MCP startup log readiness race'
status: To Do
assignee: []
created_date: '2026-12-21T16:05:00Z'
labels:
  - ci
  - site
  - test
  - browser
milestone: m-23
dependencies: []
ordinal: 249000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 50835002679 test jobs fail TestServe_mcpFlagExposesTheSiteTools: startServe returns after HTTP 200 before preview Serve emits the 'site: MCP endpoint exposed addr=... path=/mcp' log, so captureLogs misses it. TASK-239 pre-bound listener made serving start earlier, widening the race. Fix startup ordering or readiness so logs are guaranteed emitted before the test asserts, with regression coverage and no hiding of other preview races.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 TestServe_mcpFlagExposesTheSiteTools reliably observes the MCP endpoint log with configured path; regression test covers the ordering race.
- [ ] #2 No hidden watcher/TASK-240 races; preview tests, full race, lint/docs checks pass; one commit.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Reproduce/locate preview startup log vs HTTP readiness ordering. 2. Order startup logging before serving/readiness or make readiness wait for startup completion; add deterministic regression. 3. Run preview tests under race repeatedly and full gates; commit.
<!-- SECTION:PLAN:END -->
