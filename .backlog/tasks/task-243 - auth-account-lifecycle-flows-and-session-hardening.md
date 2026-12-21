---
id: TASK-243
title: 'auth: account lifecycle flows and session hardening'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - auth
  - security
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 243000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future account lifecycle from doc-16 §13: self-registration/change-password, password reset/email verification, remember-me, 2FA, logout-all/session revocation, distributed login throttle. Keep generated auth scaffold safe (CSRF/session rotation/generic creds), no framework-owned user ORM; apps own user/email delivery providers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Self-registration, change-password, password reset, and email verification flows (apps own user ORM and email delivery providers).
- [ ] #2 Remember-me, logout-all/session revocation, and 2FA.
- [ ] #3 Distributed login throttle; generated auth scaffold stays CSRF/session-rotation/generic-credentials safe.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
