---
id: TASK-264
title: 'cmd/hex: make generated config provider ship a working user-config layer'
status: Done
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T20:32:00Z'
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
- [x] #1 Generated config provider enables a working user-config layer by default at an OS-appropriate path, or exposes an explicit opt-in/flag/option (WithUserConfig-style) in the scaffold; a generated app actually loads a user override without template hand-editing.
- [x] #2 Tests cover config precedence (defaults < project config < user config < env), and configuration/init docs describe the user-file location and layering.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Generated config provider now resolves os.UserConfigDir/<binary> at runtime and enables UserDir by default; added generated-app override/error tests, config precedence test, docs/manpage updates.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: init provider_config template user config helper, generated README/AGENTS, init/config docs, manpages, config precedence test. Why: TASK-264 user override layer. Verification: gofmt clean, go build, go vet, go test -race, golangci-lint, examples, git diff --check; just check post-commit. Risks/follow-ups: unset HOME/XDG silently disables layer (empty fallback); swapi example still has commented placeholder.
<!-- SECTION:FINAL_SUMMARY:END -->
