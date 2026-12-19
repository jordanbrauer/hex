---
id: TASK-247
title: 'security: audit events, principal propagation, and event-bus hardening'
status: To Do
assignee: []
created_date: '2026-12-19T17:34:00Z'
updated_date: '2026-12-19T17:34:00Z'
labels:
  - future
  - icebox
  - security
  - platform
dependencies: []
ordinal: 247000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future platform/security work from doc-16 §13: automatic security.denied audit events, actor/queue/MCP principal propagation, event-bus hardening, distributed session/cache drivers, and auth resource/OpenAPI error-catalog introspection. Keep canonical errors/log/telemetry reporting once-per-boundary and no secrets/policy rows in events.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Security audit events and principal propagation have explicit opt-in seams and tests across HTTP/queue/MCP/actor boundaries; event-bus hardening/distributed drivers/introspection are scoped with boundary/error-safety tests.
<!-- AC:END -->
