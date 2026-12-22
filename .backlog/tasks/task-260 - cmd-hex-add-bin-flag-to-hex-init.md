---
id: TASK-260
title: 'cmd/hex: add --bin flag to hex init'
status: Done
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T20:02:00Z'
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
- [x] #1 Add a non-interactive --bin <name> flag to hex init that sets the scaffolded binary name independently of the project directory while preserving the directory-derived default and interactive prompt.
- [x] #2 Scaffold output, help, and manpages reflect --bin; tests cover explicit --bin, omitted default, and prompt precedence.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added hex init --bin flag independent of project directory, preserved directory default and interactive prompt precedence; scaffold output, help, example, wiki reference, and regenerated manpage updated with tests.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: initConfig --bin flag and prompt/flag precedence, scaffold template assertions, docs/manpage updates. Why: jobhunt feedback TASK-260. Verification: gofmt clean, go build, go vet, go test -race, just check (after commit), git diff --check. Risks/follow-ups: BinaryName validation only checks non-empty; --bin values with whitespace/path separators could propagate into generated files; test covers root.go for prompt precedence.
<!-- SECTION:FINAL_SUMMARY:END -->
