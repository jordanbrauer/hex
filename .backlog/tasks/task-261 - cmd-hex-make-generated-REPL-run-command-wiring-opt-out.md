---
id: TASK-261
title: 'cmd/hex: make generated REPL/run command wiring opt-out'
status: To Do
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T02:51:00Z'
labels:
  - cli
  - scaffolder
  - repl
  - dx
milestone: m-25
dependencies: []
type: enhancement
ordinal: 261000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Feedback from the jobhunt build: every scaffolded app unconditionally mounts `replprovider.Command(app)` / `luaprovider.RunCommand(app)` in `templates/init/root.go.tmpl` and registers `provider.Repl()` / REPL bindings in `templates/init/boot.go.tmpl`, so `--help` lists REPL/run commands even for products that never use them. The old `luaprovider.ReplCommand` has since become the first-class `hex/repl` provider (ADR-0034), but the commands are still always mounted with no init opt-out.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Add an init opt-out for generated REPL/run wiring (e.g. --repl=false or --no-repl) so scaffolded root/boot templates omit replprovider.Command, luaprovider.RunCommand, provider.Repl and REPL bindings when disabled.
- [ ] #2 Default scaffold behavior stays unchanged; tests cover both enabled and disabled scaffolds, and CLI/init docs + manpages document the flag.
<!-- AC:END -->
