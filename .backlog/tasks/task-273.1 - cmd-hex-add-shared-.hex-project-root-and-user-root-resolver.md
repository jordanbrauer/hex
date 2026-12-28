---
id: TASK-273.1
title: 'cmd/hex: add shared .hex project-root and user-root resolver'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
milestone: m-26
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/domain/generator
  - cmd/hex/app/command/init
  - lua/plugin
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-273
priority: high
type: feature
ordinal: 293000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Provide one shared resolver for project/user .hex extension roots usable by the CLI and generated apps, without changing the go.mod/module requirements of code generators. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Shared API resolves project root as the nearest ancestor containing .git or go.mod and user extension root as <UserConfigDir>/hex; missing extension dirs are no-ops; when no marker exists the project root is explicitly absent (project extensions unavailable, built-ins still work); tests cover nested cwd, .git-only, go.mod-only, no marker, missing dirs.
- [ ] #2 Existing generator.ProjectRoot go.mod/module-path behavior remains intact or is composed on the new resolver, and the shared resolver is usable outside cmd/hex by the CLI and generated apps.
- [ ] #3 Binary name `hex` is reserved so an app config dir cannot collide with the user extension root; init/scaffold rejects --bin hex with a test.
- [ ] #4 Package docs and focused tests describe root resolution, no-marker behavior, and user-dir lookup without relying on process cwd for generated apps.
<!-- AC:END -->
