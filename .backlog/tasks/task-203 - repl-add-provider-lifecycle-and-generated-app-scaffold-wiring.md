---
id: TASK-203
title: 'repl: add provider lifecycle and generated-app scaffold wiring'
status: To Do
assignee: []
created_date: '2026-12-17T01:26:00Z'
updated_date: '2026-12-17T01:26:00Z'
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
- [ ] #1 hex/repl/provider is a lifecycle provider: Register binds surface/command/registries without starting UI or doing I/O; Boot resolves shared Lua env/config/model catalog (optional) and hook FS; Shutdown cleans REPL/UI resources without closing shared Lua env.
- [ ] #2 Generated apps register provider.Repl() in app/boot.go (correct boot ordering before command use) and mount its command in app/command/root.go; scaffold templates/tests/goldens reflect wiring; no app/repl scripts are generated.
- [ ] #3 Old luaprovider.ReplCommand wiring is removed/compatibility-shimmed cleanly; scripted run remains in lua/provider as decided; command help/manpages updated where command surface changes.
- [ ] #4 Provider tests cover binding/order/no-op without optional deps, embedded hook FS, reload/shutdown, command factory, and failure cleanup; generated scaffold tests compile/boot; no provider/container.Make in Register.
- [ ] #5 gofmt/vet/build/race/lint/man-check/examples/arch pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement hex/repl/provider with options/FS/lifecycle/command factory. 2. Update generated boot/root templates and tests. 3. Retire/redirect old REPL command mounting; update manpages/help. 4. Add provider/scaffold tests and run gates.
<!-- SECTION:PLAN:END -->
