---
id: TASK-275.3
title: 'docs: generator Lua API, console prompt behavior, stubs, and trust notes'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - docs
  - lua
milestone: m-26
dependencies:
  - TASK-275.1
  - TASK-275.2
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - docs/wiki/content/reference/lua
  - docs/wiki/content/guides/lua-scripting-and-repl.md
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-275
priority: medium
type: docs
ordinal: 303000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Document the generator script stage, plan/data API, console prompt behavior, and trusted local Lua posture after the modules land. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Reference/guide pages document the generator module API, manifest-plan interaction, data tables/merge rules, skip/add semantics, dry-run behavior, Lua/Teal/Fennel entrypoints, and console module functions/errors.
- [ ] #2 Prompt/non-interactive/--yes/stderr behavior is documented for generator and command-plugin invocations, with a worked example and cross-links to trust/security pages.
- [ ] #3 Teal stubs/catalogue/manpage outputs and docs links are current; lua-check, man-check, and docs build checks pass; trust wording points to the canonical .hex root/security docs without duplicating conflicting policy.
- [ ] #4 Historical Done docs/tickets are not rewritten; live pages that mention old Lua command/plugin behavior are updated where affected by the new modules.
<!-- AC:END -->
