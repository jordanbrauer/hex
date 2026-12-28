---
id: TASK-274.1
title: 'cmd/hex: discover blueprint.toml generators and mount make invocations'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
milestone: m-26
dependencies:
  - TASK-273.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/domain/generator
  - cmd/hex/app/command/make
  - lua/plugin
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-274
priority: high
type: feature
ordinal: 297000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Discover CLI-only custom generators from project and user .hex/generator/<id>/ directories and expose them through hex make. Define the blueprint.toml contract (superset of command config.toml plus files/wires), argument/flag data, listing, collision and malformed-entry behavior. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Discovery loads .hex/generator/<id>/blueprint.toml from project and user roots via the shared resolver; id must match directory name and reject path traversal; missing roots no-op; duplicate ids across built-ins/project/user fail naming both origins; ids colliding with existing make subcommands or reserved built-in `generator` fail explicitly.
- [ ] #2 blueprint.toml schema is specified and tested: command config.toml shared fields (use/short/long/aliases/flags) plus positional args and generator-only [[files]]/[[wires]] with stable ids, template/target or file/marker/insertion fields; reserved flag names rejected; args/flags map to documented template data keys and default/validation behavior.
- [ ] #3 Custom generators appear in a listing surface (e.g. hex make --list/help) and invoke as hex make <id> with manifest flags/args; malformed generators warn when listed but fail hard with the offending file before rendering when invoked (placeholder command preserves reachable error); built-ins unchanged.
- [ ] #4 Discovery is filesystem-based only: built-in embedfs Repository.Store/Delete stay unsupported and stale consumer-registered-blueprint comments are removed; tests cover discovery, collisions, invalid ids/manifests, listing, malformed placeholder, and invocation.
<!-- AC:END -->
