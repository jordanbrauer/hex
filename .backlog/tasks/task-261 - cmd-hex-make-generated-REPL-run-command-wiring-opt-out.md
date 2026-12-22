---
id: TASK-261
title: 'cmd/hex: make generated REPL/run command wiring opt-out'
status: Done
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T20:09:00Z'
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
- [x] #1 Add an init opt-out for generated REPL/run wiring (e.g. --repl=false or --no-repl) so scaffolded root/boot templates omit replprovider.Command, luaprovider.RunCommand, provider.Repl and REPL bindings when disabled.
- [x] #2 Default scaffold behavior stays unchanged; tests cover both enabled and disabled scaffolds, and CLI/init docs + manpages document the flag.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added --repl flag (default true) to hex init; --repl=false omits replprovider/luaprovider run commands and imports, provider.Repl/bindings files, repl config source while preserving markers and Lua provider; tests cover default, disabled (with/without web) compile/help, docs/manpage updated.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: init --repl opt-out with template/config/file gating and tests; wiki/manpage updates. Why: TASK-261 scaffold opt-out. Verification: gofmt clean, go build, go vet, go test -race, just check post-commit, git diff --check. Risks/follow-ups: --repl flag-only no prompt checkbox; disabled-scaffold boot test uses --help bootstrap.
<!-- SECTION:FINAL_SUMMARY:END -->
