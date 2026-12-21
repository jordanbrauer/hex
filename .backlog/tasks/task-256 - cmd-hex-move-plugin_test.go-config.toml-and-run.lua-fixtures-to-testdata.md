---
id: TASK-256
title: 'cmd/hex: move plugin_test.go config.toml and run.lua fixtures to testdata'
status: To Do
assignee: []
created_date: '2026-12-21T19:55:00Z'
labels:
  - cli
  - testing
milestone: m-1
dependencies: []
type: chore
ordinal: 256000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
cmd/hex/app/command/plugin_test.go inlines TOML and Lua fixtures as Go string literals, violating the AGENTS.md testdata + //go:embed rule (TASK-36 out-of-scope note).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Fixtures live under cmd/hex/app/command/testdata/ and load via embedded fs.FS; no inline fixture literals remain in plugin_test.go.
<!-- AC:END -->
