---
id: TASK-12
title: Command-layer tests for cmd/hex generators
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T20:50:00Z'
labels:
  - tests
milestone: m-0
dependencies: []
references:
  - cmd/hex/app/command/
ordinal: 12000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Generator domain is well tested but the Cobra command layer is thin: controller/migration/provider/domain/adapter make-commands lack dedicated tests (init has 4 tests and make frontend 1; the other six make commands have none). Add end-to-end tests that run generators against a temp dir.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each of the six make commands without tests (controller, migration, provider, domain, adapter, command) has a black-box test that EXECUTES THE COBRA COMMAND (cmd.Execute / ExecuteContext with args+flags), not just the generator domain, against a temp project seeded with go.mod + markers.
- [ ] #2 Assertions cover the emitted files and their key content, plus marker wiring above the correct marker (hex:providers/hex:commands/hex:routes) where the command wires.
- [ ] #3 Failure modes covered per command where applicable: no project root (missing go.mod), invalid args/flags, and overwrite/force behaviour; errors assert no partial tree is left behind.
- [ ] #4 Production code changes only if required for testability through the public command API; no test-only exported methods, unexported seams, or mutable globals.
- [ ] #5 At least one test per command is shown to fail when generation is broken (mutation evidence recorded in notes); gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->
