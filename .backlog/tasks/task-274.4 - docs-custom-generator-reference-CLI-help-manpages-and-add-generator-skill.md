---
id: TASK-274.4
title: 'docs: custom generator reference, CLI help, manpages, and add-generator skill'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - docs
  - scaffolder
milestone: m-26
dependencies:
  - TASK-274.1
  - TASK-274.2
  - TASK-274.3
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - .agents/skills/add-generator/SKILL.md
  - docs/wiki/content/reference/cli
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-274
priority: medium
type: docs
ordinal: 300000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Document the CLI-only custom generator workflow and reconcile stale blueprint/TASK-13 guidance in docs and the add-generator skill after core implementation lands. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A wiki reference page covers .hex/generator layout, blueprint.toml schema/args/flags, static files/wires plan, discovery roots/collisions, malformed behavior, template dispatch, and dry-run/force/preflight semantics.
- [ ] #2 CLI reference/help/manpages for hex make and generator listing/invocation are updated and regenerated; docs links and CLI/manpage drift checks pass.
- [ ] #3 The add-generator skill removes stale user-defined-blueprint/TASK-13 guidance and explains CLI-only custom generator discovery versus built-in Blueprint registration.
- [ ] #4 Example fixtures/manifest snippets are tested or executed against the shipped CLI; docs state CLI-wide template support and no app custom preprocessors.
<!-- AC:END -->
