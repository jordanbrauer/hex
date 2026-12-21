---
id: TASK-17
title: hex/webhook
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
ordinal: 17000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Deferred subsystem per .backlog/docs/doc-2 - Follow-ups-and-Ideas.md: inbound webhook verification + outbound delivery.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/webhook outbound HMAC-signed delivery with retry over hex/queue, plus inbound signature verification (timing-safe, hex/hash HMAC).
- [ ] #2 Config + provider wiring; tests for signature round-trip, replay window, and retry.
- [ ] #3 Docs reference page.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: ACs written and approved.
<!-- SECTION:NOTES:END -->
