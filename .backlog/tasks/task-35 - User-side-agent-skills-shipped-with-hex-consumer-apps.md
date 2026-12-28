---
id: TASK-35
title: User-side agent skills shipped with hex (consumer apps)
status: To Do
assignee: []
created_date: '2026-12-04T21:23:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - agents
  - scaffolder
milestone: m-1
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - docs/adr/0017-lua-plugin-discovery.md
documentation:
  - doc-19
  - decision-37
ordinal: 35000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Skills for people building apps WITH hex: hex-generators (hex make provider/domain/adapter/controller/migration/command plus CLI-only custom generators under .hex/generator/ with blueprint.toml + tmpl/ + optional run.{lua,tl,fnl}, marker comments, dry-run), hex-plugin-authoring (app project .hex/command/ config.toml + run.lua/tl/fnl per ADR-0017 as amended by ADR-0038; CLI user-root command plugins are temporary until TASK-277; custom generators per doc-19), hex-project-layout (canonical structure, provider lifecycle, CONTEXT.md vocabulary). Open distribution question (record as backlog decision when picked up): bake into hex init template vs a hex skills/install command vs a separate versioned repo consumers vendor. Likely: templates/init ships .agents/skills/ so every scaffolded app is agent-legible from commit one, matching the long.md/example.sh agent-legible help already in cmd/hex. Authoring skills must stay aligned with doc-19/ADR-0038 and m-26 TASK-273..276; no stale TASK-13 blueprint model.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Skills authored once, spec-compliant, tool-neutral
- [ ] #2 Distribution mechanism decided and recorded as a backlog decision
- [ ] #3 hex init scaffolds or installs the skills (or documented install path)
<!-- AC:END -->
