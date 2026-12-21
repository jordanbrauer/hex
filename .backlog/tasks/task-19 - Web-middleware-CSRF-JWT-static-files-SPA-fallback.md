---
id: TASK-19
title: 'Web middleware: generic Echo rate-limit + JWT wiring'
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
  - web
milestone: m-1
dependencies: []
references:
  - .backlog/docs/doc-2 - Follow-ups-and-Ideas.md
ordinal: 19000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Remaining generic web middleware: rate-limit middleware (hex/ratelimit → Echo route middleware; auth/http login throttle is separate) and JWT verification middleware (overlaps TASK-242 JWT/JWKS guard). NOT here: CSRF (shipped TASK-226, web/csrf), static files + SPA fallback (TASK-37), vite asset bundling (decision-11: frontend is generator scaffolding), templating layout helpers (TASK-41).
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: narrowed scope — CSRF shipped in TASK-226 (de36525), vite bundling obsoleted by decision-11, JWT wiring overlaps TASK-242.
<!-- SECTION:NOTES:END -->
