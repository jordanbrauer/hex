---
id: TASK-244
title: 'auth: browser acceptance smoke test for generated auth/RBAC'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:33:00Z'
labels:
  - future
  - icebox
  - auth
  - browser
  - test
dependencies: []
ordinal: 244000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Pinned deferred browser E2E from m-20/m-21: cover generated login/logout/me, CSRF cookies/JS/HTMX, session rotation, RBAC allow/deny/401/403/404 in a real Chromium-family browser on top of existing HTTP/template tests; use hex/webtest/browser and the browser CI job with clean skip policy/artifacts.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A real-browser acceptance scenario covers generated auth login/logout/CSRF/session/RBAC flows (and no token/secret/policy leaks), runs in the existing browser CI job with clean skip/artifact policy, and complements without duplicating HTTP tests.
<!-- AC:END -->
