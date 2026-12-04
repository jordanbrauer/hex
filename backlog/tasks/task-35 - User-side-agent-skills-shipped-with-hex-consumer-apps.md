---
id: TASK-35
title: User-side agent skills shipped with hex (consumer apps)
status: To Do
assignee: []
created_date: '2026-12-04T21:23:00Z'
labels:
  - agents
  - scaffolder
milestone: m-1
dependencies: []
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Skills for people building apps WITH hex: hex-generators (hex make provider/domain/adapter/controller/migration/command, marker comments, dry-run), hex-plugin-authoring (.hex/command/ config.toml + run.lua/tl/fnl, ADR-0017), hex-project-layout (canonical structure, provider lifecycle, CONTEXT.md vocabulary). Open distribution question (record as backlog decision when picked up): bake into hex init template vs a hex skills/install command vs a separate versioned repo consumers vendor. Likely: templates/init ships .agents/skills/ so every scaffolded app is agent-legible from commit one, matching the long.md/example.sh agent-legible help already in cmd/hex. Depends conceptually on TASK-13 (custom blueprints) for the plugin-authoring skill staying accurate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Skills authored once, spec-compliant, tool-neutral
- [ ] #2 Distribution mechanism decided and recorded as a backlog decision
- [ ] #3 hex init scaffolds or installs the skills (or documented install path)
<!-- AC:END -->
