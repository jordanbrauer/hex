---
id: TASK-142
title: 'docs: reference — CLI and scaffolder'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:07:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 142000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference for the CLI: command tree/groups, init prompts, make generators (domain/adapter/provider/controller/command/migration/frontend/lua), gen man/lua, publish/version, site commands, plugin commands. Link to generated manpages and generator marker conventions; note which surfaces are generated later by decision-22.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Command reference covers every command/group and flags accurately, including hidden gen commands and marker wiring.
- [ ] #2 Examples are verified against the current binary; no stale gen-man/gen-lua spellings.
- [ ] #3 Links to guides (first app, CLI) and manpages; build/search clean.
- [ ] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->
