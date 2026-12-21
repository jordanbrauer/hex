---
id: TASK-244
title: 'auth: browser acceptance smoke test for generated auth/RBAC'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - auth
  - browser
  - test
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 244000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Pinned deferred browser E2E from m-20/m-21: cover generated login/logout/me, CSRF cookies/JS/HTMX, session rotation, RBAC allow/deny/401/403/404 in a real Chromium-family browser on top of existing HTTP/template tests; use hex/webtest/browser and the browser CI job with clean skip policy/artifacts.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Browser E2E covers generated login/logout/me, CSRF cookies/JS/HTMX, and session rotation in a real Chromium-family browser.
- [ ] #2 RBAC allow/deny/401/403/404 browser E2E using hex/webtest/browser plus clean skip policy and artifacts in the browser CI job.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
