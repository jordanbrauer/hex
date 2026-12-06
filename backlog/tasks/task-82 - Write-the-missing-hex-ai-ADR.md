---
id: TASK-82
title: Write the missing hex/ai ADR
status: To Do
assignee: []
created_date: '2026-12-06T19:21:00Z'
labels:
  - docs
  - adr
  - ai
milestone: m-0
dependencies: []
ordinal: 82000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F27. AGENTS.md requires every wrapped library to be deliberate and ADR'd, the wrapped-libraries table lists `hex/ai | charm.land/fantasy | —`, and THIRD_PARTY_NOTICES points at that table — but docs/adr stops at 0023 with nothing for `hex/ai` (fantasy dependency, Anthropic/OpenAI factories, Lua bindings). Write ADR-0025 (next free number; decision-1 now owns ADR-0024) covering scope, dependency justification, and the Lua-binding surface.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 ADR-0025 exists for hex/ai with Decision/Context/Consequences in past tense.
- [ ] #2 wrapped-libraries table cites it.
- [ ] #3 AGENTS.md/scope tables unchanged or updated consistently.
<!-- AC:END -->
