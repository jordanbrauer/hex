---
id: TASK-266.1
title: 'Web: generic Echo rate-limit middleware'
status: To Do
assignee: []
created_date: '2026-12-22T02:51:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - ratelimit
  - web
documentation:
  - doc-18
parent_task_id: TASK-266
priority: medium
type: feature
ordinal: 279000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split the rate-limit half of TASK-19 into standalone generic Echo middleware backed by hex/ratelimit; JWT verification stays with the excluded auth-adapter track.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Echo route middleware maps hex/ratelimit policies to requests with documented keying/response behavior and tests.
- [ ] #2 Reference docs updated; no JWT/JWKS work is included and TASK-19 is narrowed to auth JWT wiring only.
<!-- AC:END -->
