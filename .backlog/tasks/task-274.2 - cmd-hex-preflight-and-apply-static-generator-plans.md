---
id: TASK-274.2
title: 'cmd/hex: preflight and apply static generator plans'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
milestone: m-26
dependencies:
  - TASK-274.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/domain/generator
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-274
priority: high
type: feature
ordinal: 298000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Make static custom generator files/wires a preflighted plan through the existing generator engine so failures cannot leave partial output, with deterministic ordering and template/target path safety. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Before the first write, the plan renders all templates, validates targets/template containment, overwrite/force decisions, and all wire markers/insertions in memory; any render/parse/wire/target failure aborts with an unchanged project tree and names the offending entry/file.
- [ ] #2 Static files/wires render/apply through the existing generator engine with dry-run, force, gofmt, marker wiring, overwrite, and no-partial semantics; ordering of actions is deterministic and reported by dry-run.
- [ ] #3 Manifest entry ids allow stable references in dry-run/errors; duplicate/missing ids and template paths outside tmpl/ are rejected; target paths cannot escape the project root.
- [ ] #4 Tests cover multi-file plans where a later render or wire fails, existing wire marker success/already-wired, --dry-run/--force JSON/plain output, and built-in generator regression.
<!-- AC:END -->
