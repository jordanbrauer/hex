---
id: TASK-266
title: 'Epic: web and config completion'
status: Done
assignee: []
created_date: '2026-12-22T02:50:00Z'
updated_date: '2026-12-22T21:45:00Z'
labels: []
milestone: m-25
dependencies: []
documentation:
  - doc-18
priority: medium
type: feature
ordinal: 266000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for completing existing web/config surfaces needed by typical hex apps: standalone rate-limit middleware, config source-prefix routing, and scaffold fixes affecting generated apps.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 All web/config child tasks are Done and the parity fixture app uses rate limiting and layered config.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Parity fixture uses rate-limit middleware and layered defaults<project<user<env config in examples/parity/http_test.go and app_test.go.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-22T20:33:00Z

---

Child work landed: TASK-266.1 rate-limit middleware, TASK-21 config source-prefix routing, TASK-260..264 scaffold fixes. Epic AC awaits parity fixture app wiring in TASK-270.1.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Web/config epic complete: rate-limit middleware, config source-prefix routing, scaffold fixes, parity fixture evidence; AC1 checked.
<!-- SECTION:FINAL_SUMMARY:END -->
