---
id: TASK-260
title: 'cmd/hex: add --bin flag to hex init'
status: To Do
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - cli
  - scaffolder
  - dx
milestone: m-25
dependencies: []
type: enhancement
ordinal: 260000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Feedback from the jobhunt build (hex v0.0.8-alpha): `hex init` derives the scaffolded binary name from the project directory; non-interactive `--yes` runs cannot separate the binary name from the directory name (only the interactive prompt sets BinaryName), and `go build .` names the binary after the module directory. Workaround was scaffolding in a temp directory and moving the tree.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Add a non-interactive --bin <name> flag to hex init that sets the scaffolded binary name independently of the project directory while preserving the directory-derived default and interactive prompt.
- [ ] #2 Scaffold output, help, and manpages reflect --bin; tests cover explicit --bin, omitted default, and prompt precedence.
<!-- AC:END -->
