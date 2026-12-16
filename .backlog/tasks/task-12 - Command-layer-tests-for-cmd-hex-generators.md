---
id: TASK-12
title: Command-layer tests for cmd/hex generators
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-06T21:00:00Z'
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
- [x] #1 Each of the six make commands without tests (controller, migration, provider, domain, adapter, command) has a black-box test that EXECUTES THE COBRA COMMAND (cmd.Execute / ExecuteContext with args+flags), not just the generator domain, against a temp project seeded with go.mod + markers.
- [x] #2 Assertions cover the emitted files and their key content, plus marker wiring above the correct marker (hex:providers/hex:commands/hex:routes) where the command wires.
- [x] #3 Failure modes covered per command where applicable: no project root (missing go.mod), invalid args/flags, and overwrite/force behaviour; errors assert no partial tree is left behind.
- [x] #4 Production code changes only if required for testability through the public command API; no test-only exported methods, unexported seams, or mutable globals.
- [x] #5 At least one test per command is shown to fail when generation is broken (mutation evidence recorded in notes); gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add a shared black-box harness in cmd/hex/app/command/make/make_test.go: hextest-driven *hex.App with the generator provider, temp project seeding (go.mod + app/boot.go hex:providers + app/provider/routes.go hex:routes + app/command/root.go hex:commands), t.Chdir, cobra ExecuteContext runner, and tree snapshot helper.
2. Add per-command test files (package make_test) for provider, domain, adapter, controller, command, migration: execute the real cobra command with args/flags, assert emitted files, key content, and marker wiring above the right marker.
3. Cover failure modes per command: missing go.mod, invalid args/flags (ExactArgs, --actions, --dialect, --format), dry-run, and overwrite without --force vs --force; assert no partial tree on error.
4. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./...; mutation-check each command in a scratch copy and record evidence.
5. Independent reviewer subagent, fix findings, record notes/final summary, mark Done, one commit.

6. Follow-up: harness helpers live in harness_test.go (not make_test.go as originally planned); make_test.go holds the cross-command table.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implementation: black-box command-layer suite under cmd/hex/app/command/make/ (package make_test). harness_test.go builds a booted *hex.App via hextest.NewApp(t, provider.Generator()) so every command resolves the real generator Service from the container, seeds a temp project (go.mod + app/boot.go // hex:providers + app/provider/routes.go // hex:routes with the blank controller import + app/command/root.go // hex:commands), chdirs with t.Chdir (no env backdoor), and runs each command through cobra ExecuteContext with args+flags. Per-command files assert emitted files, key content, and marker wiring above the correct marker (mustWireAbove mirrors generator.markerLineIndex bare-line semantics). make_test.go holds the cross-command table so ExactArgs, missing go.mod, --format validation, and --dry-run are covered for all six; error cases assert an unchanged project tree.

Controller choice: seeded the documented prerequisite (// hex:routes plus the blank app/controller import) so the happy path wires routes, and also asserted the missing-routes.go error path. Observed (not fixed, out of scope): the controller file is rendered before route wiring, so that error leaves app/controller/<name>.go behind — the command is not transactional there. The test pins that current behaviour explicitly so a future fix is a deliberate test change.

Migration choice: targets carry a UTC timestamp, so a same-second rerun collides while a later rerun writes a new pair — there is no stable overwrite-refusal case. --force rerun is covered (must stay green and leave a matched up/down pair); writeFile refusal semantics are covered by the other five generators, which share the path.

Mutation evidence (applied in place, then restored; suite green afterwards): provider wiring symbol -> TestMakeProvider_writesProviderAndWiresBoot FAIL; domain entity target -> TestMakeDomain_writesTheDomainPackage FAIL; adapter target -> TestMakeAdapter_defaultsToSQLite FAIL; controller route path/verb -> TestMakeController_* FAIL; command group registration symbol -> TestMakeCommand_groupCreatesGroupRootAndWiresBothLevels FAIL; migration table name -> TestMakeMigration_writesTimestampedPair FAIL. Reviewer independently reproduced six equivalent mutations and confirmed restore.

Pre-existing issues found while writing coverage (not fixed — this ticket is test-only per AC#4; both deserve follow-up tickets): (1) `hex make command <name> --group <g> --dry-run` errors because the group root is only projected, then WireMarker tries to read it (verified with the built CLI: exit 1, no such file, tree untouched); (2) make controller renders the controller before checking app/provider/routes.go, so the failure is non-transactional (verified: file left behind).

Verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race -count=1 ./... green (84 packages ok); scoped package green at -count=3. golangci-lint is not installed on this machine for the implementer, so just lint/just check were deferred to CI; the round-2 reviewer ran CI-pinned golangci-lint v2.12.2 with the repo config on the package (0 issues).

Review: two independent subagent rounds. Round 1: ACs 5/5 PASS, 0 blocking. Round 2 (after non-blocking test-coverage improvements): ACs 5/5 PASS, 0 blocking.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added eight black-box test files under cmd/hex/app/command/make/ (package make_test) covering the six previously-untested make generators (controller, migration, provider, domain, adapter, command). No production code changed.

Why: the generator domain was well tested but the Cobra command layer — argument/flag handling, project-root resolution, name normalisation, marker wiring, overwrite/--force, dry-run, output format — had no tests.

How: hextest.NewApp with the CLI generator provider boots the real container; a temp project seeded with go.mod, // hex:providers, // hex:routes (plus the blank controller import), and // hex:commands is entered with t.Chdir; each test builds the command with New(app) and runs it via cobra ExecuteContext with args+flags. Tree snapshots prove failing runs leave no partial tree, and mustWireAbove asserts registrations land above the correct marker line.

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./... (84 packages ok); scoped package green at -count=3. Six per-command mutations each made the corresponding test fail (evidence in notes); an independent reviewer reproduced six mutations. Lint deferred to CI (golangci-lint absent locally); round-2 reviewer ran CI-pinned golangci-lint v2.12.2 with repo config — 0 issues.

Risks/limits: controller's missing-routes.go path is non-transactional (pre-existing, pinned in the test); migration has no stable overwrite-refusal case (timestamped targets) — force rerun covered instead; pre-existing --group --dry-run bug documented in notes for follow-up.
<!-- SECTION:FINAL_SUMMARY:END -->
