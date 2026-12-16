---
id: TASK-194
title: 'model: add CLI Cobra projection'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T23:59:00Z'
labels:
  - model
  - cli
  - feature
milestone: m-14
dependencies:
  - TASK-190
  - TASK-191
ordinal: 194000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the model CLI adapter: programmatically build Cobra command groups/commands for selected model actions using existing cli/Cobra and lua/plugin command-building conventions. Flags/args derive from model/action input metadata and httpx/cli tags; handlers invoke the same action dispatcher. Manual Cobra commands and Lua CLI plugins coexist.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A model CLI adapter builds Cobra command trees for enabled actions (default group/action names plus overrides) with flags/args from input metadata and clear usage/errors.
- [x] #2 Commands invoke the same model action dispatcher (no duplicated validation/hooks/transactions) and format outputs/errors consistently.
- [x] #3 Manual Cobra commands and .hex/command Lua plugins remain supported; model commands can be mounted in app/command/root.go using generated/registered wiring.
- [x] #4 Tests cover command tree generation, flags/args, invocation, errors, action disable/rename, and coexistence; no path-specific or codegen-only assumptions.
- [x] #5 Help/docs/manpages updated for new command surfaces; go build/vet/race/lint pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add internal/clifield reflection helper and model/cli adapter (Options/New/Groups/Group/Command/Mount + Mount helper) deriving Cobra groups/actions/flags/args from cached model/action metadata and cli tags, with selection/disabled/rename overrides.
2. Bind CLI flags/args into typed model/custom inputs and dispatch through shared model.Dispatcher; encode outputs via cli surface visibility/names and return contextualized bind/dispatch errors.
3. Add black-box modelcli_test tests with embedded testdata fixtures covering tree/group naming, flags/args, selection/disabled/renamed/custom actions, invocation success/validation/typed errors, shared dispatcher/hooks/transactions/policy, manual Cobra + Lua plugin coexistence, and architecture boundaries.
4. Add ADR-0033 and update ADR-0029 roster; verify gofmt/build/vet/race, targeted tests, just lint, just arch, independent review, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented optional package-only CLI Cobra projection in hex/model/cli (package modelcli) plus shared internal clifield reflection helper and ADR-0033.

Key decisions/evidence:
- Adapter/Options/New builds Cobra command groups per model collection (`widgets`, `blog_posts` etc; GroupNames override) with one subcommand per enabled action (default index/show/store/update/destroy + custom actions; Actions whitelist/disabled filtering; ActionNames override). Unknown/disabled/unselected selections, duplicate names, invalid names, and unsupported flag types fail at construction.
- Commands derive flags/args/help from cached ModelSchema/Action metadata and settled cli surface tags (default snake_case, cli:"-" hidden; readonly/transient/relation fields excluded from writes). index flags limit/offset; show/update/destroy primary positional arg; store/update typed flags; custom struct inputs flags; scalar/slice/time/bytes custom inputs positional value; empty struct no args/flags. Flag binding supports strings, bools, ints/uints/floats, time.Time RFC3339, []byte base64, scalar slices (including repeated bool flags), and nullable pointers.
- Handlers bind typed input and invoke shared model.Dispatcher directly, preserving validation, policy, hooks, transactions, interceptors, and typed model/error context with no duplicate action logic. Outputs are JSON encoded to cmd.OutOrStdout using CLI surface names/visibility (cycle-guarded; generic json/yaml/toml ignored). Bind/encode/write errors carry model/action context.
- Mount/Adapter.Mount mounts generated groups onto Cobra roots without replacing existing commands; modelcli.Mount helper wires from app/command/root.go. Tests prove coexistence with manual Cobra commands and .hex/command Lua plugins, atomic collision refusal, and catalog resolution from hex/model/provider container binding after Bootstrap.
- Black-box modelcli_test tests with embedded testdata fixtures (tree.json, outputs/*.json, plugin/hello/*) cover tree/group naming, flags/args/help, selection/disabled/renamed/custom actions, invocation success/validation/typed/bind/cyclic errors, shared dispatcher/hooks/transactions/policy, coexistence/wiring, and architecture boundaries. ADR-0033 added; ADR-0029 roster updated; no cmd/hex command tree change so manpages unchanged (man-check clean); user-facing docs/example left to TASK-196/TASK-195 per scope.
- Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./...; just lint (golangci-lint 0 issues); just arch pass.
- Review: round 1 found 1 blocking bool-slice flag bug plus 2 non-blocking notes (all fixed and tested); round 2 verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/model/cli (modelcli Adapter/Options/New/Groups/Group/Command/Mount + modelcli.Mount, typed flag binding and CLI-surface JSON encoding with cycle guard, tests with embedded fixtures), hex/model/internal/clifield, ADR-0033, and ADR-0029 package roster update. Why: project enabled model actions into Cobra command trees that call the shared model.Dispatcher while coexisting with manual commands and Lua plugins and keeping model core Cobra-free. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just lint (0 issues), just arch; independent reviewer round 2 5/5 ACs PASS, 0 blocking findings. Risks: apps must wire catalog resolution/mounting in app/command/root.go after Bootstrap; CLI output is JSON for all actions; models contributed during another provider Boot must be in catalog before command tree construction.
<!-- SECTION:FINAL_SUMMARY:END -->
