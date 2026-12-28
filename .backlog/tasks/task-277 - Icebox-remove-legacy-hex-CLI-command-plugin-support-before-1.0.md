---
id: TASK-277
title: 'cmd/hex: remove legacy CLI command-plugin support before 1.0'
status: To Do
assignee: []
created_date: '2026-12-28T19:50:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - icebox
  - lua
  - cli
milestone: m-24
dependencies:
  - TASK-273.2
  - TASK-275.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/app/command/root.go
  - lua/plugin
documentation:
  - doc-19
  - decision-37
priority: low
type: chore
ordinal: 292000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from decision-37/ADR-0038: the hex CLI temporarily loads command plugins from <UserConfigDir>/hex/command/. Remove that legacy CLI surface before 1.0 while keeping app project .hex/command plugins. Per doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 The hex CLI no longer discovers or executes command plugins from <UserConfigDir>/hex/command/; generated-app project .hex/command plugin loading is unchanged.
- [ ] #2 ADR-0038/doc-19 "for now" wording, CLI docs/help, reference pages (lua plugin/runtime, CLI overview/gen/model CLI), SECURITY.md, threat model, and affected manpages (regenerated) no longer advertise CLI command plugins or user-root command loading.
- [ ] #3 Tests cover CLI command-plugin absence and continued app project .hex/command execution, including scaffolded-app tests; lua-check/man-check/docs checks pass.
<!-- AC:END -->
