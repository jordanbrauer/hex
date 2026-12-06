---
id: TASK-28
title: 'Lua plugin sandbox posture: document trusted model + icebox hardening'
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-06T21:01:00Z'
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

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 lua/plugin package doc states the trust model: repo-local, trusted code with the same authority as a Makefile/git hook; full environment (os/io/require plus app-preloaded modules); no sandbox exists.
- [ ] #2 SECURITY.md Scope states the same posture and the tripwire: nothing may load non-repo-local Lua (third-party generators, remote plugins, config publish) before TASK-86 sandbox mode lands.
- [ ] #3 ADR-0017 carries a short pointer to decision-6/TASK-28/TASK-86 so the deferral is visible from the original decision record.
- [ ] #4 No production code changes; markdown links resolve; gofmt/vet/test unaffected and green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-6 (accepted 2026-12-06) selected option 1: accept + document for 1.0; TASK-86 tracks sandbox mode. This ticket is docs-only.
<!-- SECTION:NOTES:END -->
