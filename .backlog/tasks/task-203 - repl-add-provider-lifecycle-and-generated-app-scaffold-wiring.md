---
id: TASK-203
title: 'repl: add provider lifecycle and generated-app scaffold wiring'
status: Done
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T02:27:00Z'
labels:
  - repl
  - cli
  - scaffolder
  - feature
milestone: m-15
dependencies:
  - TASK-201
  - TASK-202
ordinal: 203000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add hex/repl/provider first-class integration and update generated app scaffolds: register provider.Repl() in app/boot.go and mount its repl command in app/command/root.go; provider Register binds surface/services with no UI/I/O, Boot resolves shared Lua env/optional model catalog/config and embedded app/repl hooks, Shutdown cleans UI/hook resources without closing shared Lua env. Keep scripted run in lua/provider; retire/redirect old luaprovider.ReplCommand wiring; update templates/goldens/manpages as needed.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/repl/provider is a lifecycle provider: Register binds surface/command/registries without starting UI or doing I/O; Boot resolves shared Lua env/config/model catalog (optional) and hook FS; Shutdown cleans REPL/UI resources without closing shared Lua env.
- [x] #2 Generated apps register provider.Repl() in app/boot.go (correct boot ordering before command use) and mount its command in app/command/root.go; scaffold templates/tests/goldens reflect wiring; no app/repl scripts are generated.
- [x] #3 Old luaprovider.ReplCommand wiring is removed/compatibility-shimmed cleanly; scripted run remains in lua/provider as decided; command help/manpages updated where command surface changes.
- [x] #4 Provider tests cover binding/order/no-op without optional deps, embedded hook FS, reload/shutdown, command factory, and failure cleanup; generated scaffold tests compile/boot; no provider/container.Make in Register.
- [x] #5 gofmt/vet/build/race/lint/man-check/examples/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add hex/repl/provider lifecycle provider (Register bindings, Boot Lua/config/catalog/hooks, Shutdown cleanup) plus standalone command factory.
2. Remove luaprovider.ReplCommand and update CLI/examples/generated app templates to register provider.Repl() and mount replprovider.Command(app); keep ReplBindings // hex:repl seam and no app/repl script generation.
3. Add black-box provider and scaffold tests covering lifecycle order, optional deps, hook FS/load/reload/shutdown, failure cleanup, command factory, no Make in Register, and generated app compile/boot.
4. Regenerate CLI manpages and run gofmt/build/vet/race/arch/man-check/examples gates.
5. Independent review (max 2 rounds), update backlog ACs/notes/summary, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/repl/provider lifecycle integration and scaffold wiring. Provider Register creates and binds *Service plus commands/hud/hooks/keymaps registries with lazy container closures (no I/O, UI, goroutines, or container.Make); Boot resolves shared *lua.Environment, optional config store (repl.mode), optional *model.Catalog adapter (cached ModelCount/ActionCount), app/env metadata, production banner, repl/lua Adapter + Scope, installs require("repl"), and loads optional embedded app/repl hook FS; failures close partial scope/adapter and leave shared Lua env open. Shutdown closes scope (unregistering commands/HUD/keymaps/hooks and removing require("repl") preload) and adapter sessions without closing the shared env; Boot/Shutdown support clean reload. Added replprovider.Command(app) factory using the embeddable component with adapter/registries/catalog/mode override/history on TTY and preserving scripted lua/repl loop for piped input. Removed retired lua/provider.ReplCommand/repl.go and migrated CLI, examples, model/lua tests, and generated templates to provider.Repl() + replprovider.Command(app); kept ReplBindings // hex:repl seam, scripted lua/provider.RunCommand unchanged, and generated no app/repl script files. Added app/provider/repl.go template and boot-order placement after // hex:providers so generated providers boot before Repl; regenerated docs/man/hex.1.md for updated repl help. Tests cover Register bindings/no-Make, optional dependency no-op, config/catalog/banner/embedded hook FS, command factory/scripted modes/failures, shutdown/reload cleanup/shared-env survival, partial hook failure cleanup, missing Lua env, scaffold wiring/no app/repl, and generated app go mod tidy/build/help/repl boot. Evidence: gofmt -l . empty, go build ./..., go vet ./..., go test -race ./... all green, go test -run '^TestArchitecture_' ./, just examples all modules green, golangci-lint run ./... 0 issues, go run ./cmd/hex gen man matches working tree docs/man diff (only repl help text changed). Independent reviewer round 1: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/repl/provider lifecycle Provider/Service/Command, removed luaprovider.ReplCommand, wired provider.Repl() and replprovider.Command(app) into CLI/examples/scaffold templates, updated example module sums and docs/man/hex.1.md, and added black-box provider/scaffold/generated-app tests/fixtures. Why: TASK-203 implements ADR-0034/doc-14 lifecycle provider and generated-app scaffold wiring while keeping ReplBindings // hex:repl seam, scripted run in lua/provider, and no app/repl script generation. Verification: gofmt/build/vet/test -race ./..., architecture tests, just examples, golangci-lint 0 issues, man generation stable; reviewer 5/5 ACs PASS, 0 blockers. Risks: docs/wiki stale ReplCommand references remain for TASK-205; TASK-204 hidden browser/HUD segments remain out of scope; interactive TTY branch is covered via ComponentOptions/unit seams rather than a real TTY.
<!-- SECTION:FINAL_SUMMARY:END -->
