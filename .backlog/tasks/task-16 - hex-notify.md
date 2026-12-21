---
id: TASK-16
title: hex/notify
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
ordinal: 16000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred subsystem per .backlog/docs/doc-2 - Follow-ups-and-Ideas.md: notifications on top of mail/webhook channels.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/notify package + provider composing hex/mail and webhook channels behind a channel interface, with queue offload via hex/queue.
- [ ] #2 Fake-channel tests; decision-18 Lua descriptor + generated Teal stub if exposed.
- [ ] #3 Docs reference page.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: ACs written and approved.
<!-- SECTION:NOTES:END -->
