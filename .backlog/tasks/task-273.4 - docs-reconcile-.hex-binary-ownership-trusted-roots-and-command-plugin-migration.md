---
id: TASK-273.4
title: >-
  docs: reconcile .hex binary ownership, trusted roots, and command-plugin
  migration
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - docs
  - security
milestone: m-26
dependencies:
  - TASK-273.2
  - TASK-273.3
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - SECURITY.md
  - lua/plugin
  - docs/wiki/content/reference/lua/plugin.md
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-273
priority: medium
type: docs
ordinal: 296000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Bring live documentation in line with the binary ownership split and trusted project/user .hex roots after the loader changes land, including guidance for existing projects whose .hex/command plugins no longer run in the hex CLI. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 SECURITY.md, lua/plugin package docs, docs/wiki reference lua plugin/runtime and guides (lua scripting/REPL, deploy/observe/secure, CLI overview/gen, model CLI, operations threat model), and affected manpages (hex.1.md, hex.7.md via regeneration) describe project .hex/command app plugins, temporary user-root CLI commands, CLI-only generators, and trusted local roots.
- [ ] #2 ADR-0017/decision-6/ADR-0038/doc-19 cross-references are consistent with the shipped behavior and remove stale non-repo-local tripwire wording; historical ADR bodies remain historical where appropriate.
- [ ] #3 Migration guidance tells existing projects/apps how to move or adapt .hex/command plugins previously loaded by the hex CLI, including the --repl=false app behavior.
- [ ] #4 Docs build/link checks and manpage/lua drift checks pass.
<!-- AC:END -->
