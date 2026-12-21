---
id: TASK-249
title: 'ci: fix preview MCP startup log readiness race'
status: Done
assignee: []
created_date: '2026-12-21T16:05:00Z'
updated_date: '2026-12-21T16:09:00Z'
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
- [x] #1 TestServe_mcpFlagExposesTheSiteTools reliably observes the MCP endpoint log with configured path; regression test covers the ordering race.
- [x] #2 No hidden watcher/TASK-240 races; preview tests, full race, lint/docs checks pass; one commit.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Gate the preview listener until startup logging and watcher setup complete.
2. Open the gate only after logServing/logMCP/watcher startup so HTTP readiness cannot race diagnostics.
3. Verify MCP log test repeatedly under race, full preview/race gates, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added readyListener gate around preview listener; HTTP Accept blocks until logServing/logMCP/watcher startup complete. Reproduced/verified TestServe_mcpFlagExposesTheSiteTools and prebound/bind-error tests under -race repeatedly; full site/preview package and full race pass.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: preview listener gate ordering startup logs/watcher before accepting requests. Verification: repeated MCP/prebound preview tests, full site/preview package, full race, lint/build/vet; one commit.
<!-- SECTION:FINAL_SUMMARY:END -->
