---
id: TASK-247
title: 'security: audit events, principal propagation, and event-bus hardening'
status: To Do
assignee: []
created_date: '2026-12-19T17:34:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - security
  - platform
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 247000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future platform/security work from doc-16 §13: automatic security.denied audit events, actor/queue/MCP principal propagation, event-bus hardening, distributed session/cache drivers, and auth resource/OpenAPI error-catalog introspection. Keep canonical errors/log/telemetry reporting once-per-boundary and no secrets/policy rows in events.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Automatic security.denied audit events and principal propagation across actor/queue/MCP.
- [ ] #2 Event-bus hardening.
- [ ] #3 Distributed session/cache drivers and auth resource/OpenAPI error-catalog introspection; canonical errors once-per-boundary, no secrets or policy rows in events.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
