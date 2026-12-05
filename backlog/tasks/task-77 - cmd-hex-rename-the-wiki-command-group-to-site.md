---
id: TASK-77
title: 'cmd/hex: rename the wiki command group to site'
status: To Do
assignee: []
created_date: '2026-12-05T20:21:00Z'
labels:
  - chore
  - cli
milestone: m-3
dependencies: []
ordinal: 77000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner call: the CLI group is a site generator, not a wiki-only tool. Rename `hex wiki serve|build` to `hex site serve|build` (scope set by decision-13; gated on it). Update: cmd/hex/app/command/wiki → .../site (package name, imports, root.go wiring, marker comments), per-command long.md/example.sh, manpage regeneration (go run ./cmd/hex gen-man + docs/man commit), README/CONTRIBUTING/AGENTS/skills/justfile and CI-comment references, docs/wiki and examples/wiki READMEs. If decision-13 chooses CLI-only, engine package/config/tokens stay `wiki`; if it chooses more, follow the decision. Keep tests black-box and update build-test assertions that name the command. No behaviour change beyond the name.
<!-- SECTION:DESCRIPTION:END -->
