---
id: TASK-122
title: 'lua: application-level configuration for enabling/disabling Lua modules'
status: To Do
assignee: []
created_date: '2026-12-07T19:00:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - lua
  - feature
  - icebox
  - needs-decision
milestone: m-24
dependencies: []
references:
  - decision-33
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
documentation:
  - decision-37
  - doc-19
ordinal: 122000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-07): track application-level configuration that controls which Lua modules are enabled. Shape is undecided and does not block anything today - this is a placeholder for later work.

Open design questions to settle first: config shape (boolean per module, allow/deny lists, profiles, per-environment values, or a richer capability object); default (all enabled); precedence between provider installation and config; what a script sees for a disabled module (absent require vs a clear error); whether disabling is global or per-environment; whether it can depend on other modules; how the REPL/CLI exposes the effective set; validation of unknown names; interaction with the provider lifecycle (Register-time install) and with decision-6 as amended by decision-37/ADR-0038 (trusted project/user .hex roots; TASK-86 optional post-1.0). Generator/console extension-runtime preloads from TASK-275 are not app-level Lua modules toggled by this ticket.

Do not implement before the shape is accepted; the ticket may be split into decision + implementation at pickup. Note that TASK-104 (uniform descriptor migration) makes a uniform toggle easier, but this is not a hard dependency.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A decision records the configuration shape, default, precedence, disabled-module behaviour and validation rules before any code.
- [ ] #2 Implementation (after acceptance) can disable at least one module via config while all modules remain enabled by default; scripts get a clear, documented result when requiring a disabled module.
- [ ] #3 Unknown module names/config values fail validation (or are explicitly ignored per the decision) and are tested.
- [ ] #4 Tests cover enabled/disabled behaviour, provider registration, and the REPL/CLI effective set; docs updated.
- [ ] #5 No behaviour change for applications that do not opt in.
<!-- AC:END -->
