---
id: TASK-28
title: 'Lua plugin sandbox posture: document trusted model + icebox hardening'
status: Done
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-06T21:04:00Z'
labels:
  - security
  - lua
milestone: m-0
dependencies: []
references:
  - .backlog/decisions/
ordinal: 28000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
ADR-0017 ships .hex/command/ plugins with no sandboxing; doc-4 flags the Lua surface. Either document the trusted-code threat model (plugin docs + SECURITY.md) or schedule restricted LState profiles. Blocked on decision-6.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 lua/plugin package doc states the trust model: repo-local, trusted code with the same authority as a Makefile/git hook; full environment (os/io/require plus app-preloaded modules); no sandbox exists.
- [x] #2 SECURITY.md Scope states the same posture and the tripwire: nothing may load non-repo-local Lua (third-party generators, remote plugins, config publish) before TASK-86 sandbox mode lands.
- [x] #3 ADR-0017 carries a short pointer to decision-6/TASK-28/TASK-86 so the deferral is visible from the original decision record.
- [x] #4 No production code changes; markdown links resolve; gofmt/vet/test unaffected and green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add the explicit trust model to the lua/plugin package doc (repo-local trusted code, full hex/lua environment incl. os/io/require + app-preloaded modules, no sandbox, matches Makefile/git-hook authority).
2. Add the same posture plus the tripwire (no non-repo-local Lua before TASK-86) to the SECURITY.md Scope section.
3. Append a short pointer to decision-6/TASK-28/TASK-86 in docs/adr/0017-lua-plugin-discovery.md.
4. Verify: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./..., and every added markdown link resolves to an existing path; lint deferred to CI (golangci-lint not installed). No production code changes.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Decision-6 (accepted 2026-12-06) selected option 1: accept + document for 1.0; TASK-86 tracks sandbox mode. This ticket is docs-only.

Implemented: added a "# Trust model" section to the lua/plugin package doc (repo-local trusted code, Makefile/git-hook/test-helper authority, full hex/lua environment with os/io/require plus the disk/log preloads and app modules via WithModule, no sandbox exists); added a "### Lua plugins (.hex/command/)" subsection under SECURITY.md Scope with the same posture and the tripwire (no third-party generator install, remote plugin registry, or config-publish flow before TASK-86); appended a pointer to decision-6/TASK-28/TASK-86 in ADR-0017. No production code changed — the plugin.go diff is package-doc comments only.

Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (84 packages ok, 0 FAIL); `go run ./cmd/hex gen-man` produced no docs/man diff; SECURITY.md's only new markdown link (docs/adr/0017-lua-plugin-discovery.md) resolves. Lint deferred to CI (golangci-lint not installed locally). Review: independent subagent 4/4 ACs pass, 0 blocking findings across two rounds.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: lua/plugin/plugin.go package doc (new "# Trust model" section), SECURITY.md Scope (new "Lua plugins (.hex/command/)" subsection with the decision-6 tripwire), docs/adr/0017-lua-plugin-discovery.md (short pointer to decision-6/TASK-28/TASK-86).
Why: decision-6 accepted the unsandboxed, trusted-repo-local posture for 1.0 and the gap was that the threat model was implicit. This documents it and blocks non-repo-local Lua on TASK-86.
Verification: gofmt clean, go build, go vet, go test -race (84 packages ok, 0 FAIL), no docs/man drift, new markdown link resolves. No production code changed.
Risks: docs only; the posture wording now appears in plugin.go, SECURITY.md and ADR-0017 and must be kept in sync when TASK-86 lands.
<!-- SECTION:FINAL_SUMMARY:END -->
