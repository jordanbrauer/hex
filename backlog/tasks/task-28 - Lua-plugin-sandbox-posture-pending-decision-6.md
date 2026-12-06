---
id: TASK-28
title: 'Lua plugin sandbox posture: document trusted model + icebox hardening'
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-06T20:23:00Z'
labels:
  - security
  - lua
milestone: m-0
dependencies: []
references:
  - backlog/decisions/
ordinal: 28000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0017 ships .hex/command/ plugins with no sandboxing; doc-4 flags the Lua surface. Either document the trusted-code threat model (plugin docs + SECURITY.md) or schedule restricted LState profiles. Blocked on decision-6.
<!-- SECTION:DESCRIPTION:END -->
