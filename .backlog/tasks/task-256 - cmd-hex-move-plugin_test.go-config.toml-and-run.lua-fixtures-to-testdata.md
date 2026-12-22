---
id: TASK-256
title: 'cmd/hex: move plugin_test.go config.toml and run.lua fixtures to testdata'
status: Done
assignee: []
created_date: '2026-12-21T19:55:00Z'
updated_date: '2026-12-22T01:39:00Z'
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
- [x] #1 Fixtures live under cmd/hex/app/command/testdata/ and load via embedded fs.FS; no inline fixture literals remain in plugin_test.go.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add testdata/config.toml and testdata/run.lua with the existing inline fixtures.
2. Embed testdata via //go:embed and load fixtures through fs.FS in plugin_test.go, writing them into the temp .hex/command/hello plugin dir.
3. Verify with gofmt -l ., go build ./..., go vet ./..., go test -race ./... (and targeted plugin test).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Moved plugin_test.go TOML/Lua fixtures to cmd/hex/app/command/testdata/{config.toml,run.lua}; embedded testdata via //go:embed and loaded files through fs.ReadFile (fs.FS), writing them into the temp .hex/command/hello plugin dir. Test behavior preserved.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: extracted inline config.toml and run.lua fixtures from cmd/hex/app/command/plugin_test.go into cmd/hex/app/command/testdata and loaded them through embed.FS + fs.ReadFile.
Why: satisfies AGENTS.md testdata + //go:embed rule for fixtures.
Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./...; targeted go test -race -count=1 ./cmd/hex/app/command/... pass. golangci-lint/just check unavailable locally, deferred to CI.
Risks: none; fixtures copied verbatim, test behavior unchanged.
<!-- SECTION:FINAL_SUMMARY:END -->
