---
id: TASK-243
title: 'auth: account lifecycle flows and session hardening'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:33:00Z'
labels:
  - future
  - icebox
  - auth
  - security
dependencies: []
ordinal: 243000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future account lifecycle from doc-16 §13: self-registration/change-password, password reset/email verification, remember-me, 2FA, logout-all/session revocation, distributed login throttle. Keep generated auth scaffold safe (CSRF/session rotation/generic creds), no framework-owned user ORM; apps own user/email delivery providers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Registration/password change/reset/verification/2FA/remember-me/logout-all flows have explicit provider seams, secure defaults, CSRF/session/throttle tests, and generated-scaffold or recipe docs; no plaintext secrets or enumeration leaks.
<!-- AC:END -->
