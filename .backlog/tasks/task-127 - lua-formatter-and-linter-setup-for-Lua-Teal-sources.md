---
id: TASK-127
title: 'lua: formatter and linter setup for Lua/Teal sources'
status: To Do
assignee: []
created_date: '2026-12-07T19:46:00Z'
updated_date: '2026-12-21T19:54:00Z'
labels:
  - lua
  - tooling
  - icebox
  - needs-decision
milestone: m-24
dependencies: []
references:
  - decision-34
ordinal: 127000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-07): add a Lua code formatter/linter setup eventually. Shape is open and does not block anything. Decide the tools (e.g. stylua and selene for .lua; what handles .tl/Teal?), scope (examples, site theme scripts, plugin scripts, REPL testdata; exclude vendored Fennel/Teal and generated .d.tl stubs), recipes (just lua-fmt / lua-lint or fmt/lint integration), CI wiring, editor configs, and whether generated stubs are excluded by extension/path. Naming conventions (TASK-126) are enforced separately; the linter setup may add a check if feasible.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A decision/ticket records the formatter+linter tools, scope/exclusions and CI/local recipes.
- [ ] #2 Formatting is idempotent and checked in CI; generated stubs and vendored sources are excluded.
- [ ] #3 Lint rules are documented (including any Teal limitations), with an initial clean run or a tracked baseline.
- [ ] #4 No new dependencies until the tool decision is accepted; no production behavior change.
<!-- AC:END -->
