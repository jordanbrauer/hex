---
id: TASK-264
title: 'cmd/hex: make generated config provider ship a working user-config layer'
status: To Do
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - cli
  - scaffolder
  - config
  - dx
milestone: m-25
dependencies: []
type: enhancement
ordinal: 264000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Feedback from the jobhunt build: the scaffolded app/provider/config.go template ships `// UserDir: "~/.config/{{.BinaryName}}"` commented out, so generated apps have only framework defaults -> config/*.toml -> env. The framework config.Config/Provider already exposes UserDir, but enabling it requires hand-editing or inventing a UserSource; jobhunt ended up writing its own user-layer config source.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Generated config provider enables a working user-config layer by default at an OS-appropriate path, or exposes an explicit opt-in/flag/option (WithUserConfig-style) in the scaffold; a generated app actually loads a user override without template hand-editing.
- [ ] #2 Tests cover config precedence (defaults < project config < user config < env), and configuration/init docs describe the user-file location and layering.
<!-- AC:END -->
