---
id: TASK-273
title: 'Epic: extension discovery and command-plugin ownership split'
status: To Do
assignee: []
created_date: '2026-12-28T19:50:00Z'
updated_date: '2026-12-28T19:52:00Z'
labels:
  - scaffolder
  - lua
  - docs
  - security
milestone: m-26
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - lua/plugin
  - cmd/hex/app/command/root.go
  - cmd/hex/infrastructure/embedfs/templates/init
documentation:
  - doc-19
  - decision-37
priority: high
type: feature
ordinal: 288000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Outcome epic for the unified .hex extension root convention and binary-scoped command-plugin ownership: shared root resolver, CLI user-root legacy command loading, generated-app project .hex/command loading with app runtime, and docs/trust/migration reconciliation. Implements decision-37, ADR-0038, doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All child tasks are Done: shared .hex root resolver, CLI user-root-only legacy command plugins, generated-app project .hex/command loading with app runtime bindings, and docs/security/migration reconciliation.
- [ ] #2 `hex` CLI loads command plugins only from <UserConfigDir>/hex/command; generated apps load project .hex/command with app Lua bindings; neither loads generators or the other binary's command root.
- [ ] #3 Docs, SECURITY.md, lua/plugin docs, ADR/decision notes, wiki pages, and manpages describe the split, trusted roots, and migration path; tests cover resolver, loaders, and failure modes.
<!-- AC:END -->
