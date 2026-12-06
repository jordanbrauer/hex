---
id: TASK-90
title: Request-time site hooks (post-1.0, icebox)
status: To Do
assignee: []
created_date: '2026-12-06T20:11:00Z'
labels:
  - icebox
  - site
milestone: m-1
dependencies: []
ordinal: 90000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from decision-14 open item 3 (2026-12-06). v1 hooks are build/reload-time only. Design a request-time seam on top: request.received / request.context filters and response.html actions for the dynamic serve path. Must answer: interaction with the immutable built Site (per-request rendering cost, caches), when request hooks run in static `site build` (probably never), failure policy (tolerant like actions), and how this relates to hex/web middleware (probably a thin adapter, not a competing mechanism). Not before decision-6 sandbox posture/TASK-86 is thought through.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Design doc/decision covers cost model, caching, and static-build behaviour before code.
- [ ] #2 Failure policy and hook-registry freezing respected.
- [ ] #3 No per-request hook executes during `hex site build`.
<!-- AC:END -->
