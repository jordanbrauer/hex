---
id: TASK-15
title: hex/mail
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
milestone: m-1
dependencies: []
references:
  - .backlog/docs/doc-2 - Follow-ups-and-Ideas.md
ordinal: 15000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred subsystem per .backlog/docs/doc-2 - Follow-ups-and-Ideas.md: mailer with drivers (SMTP first).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/mail package + provider: Transport interface, templated message rendering, SMTP driver first (wraps wneessen/go-mail), config namespace + env fallback.
- [ ] #2 Fake-transport tests; provider lifecycle Register → Boot → Shutdown; decision-18 Lua descriptor + generated Teal stub if exposed.
- [ ] #3 Docs reference page; SES/SendGrid drivers stay deferred.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: ACs written and approved.
<!-- SECTION:NOTES:END -->
