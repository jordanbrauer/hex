---
id: TASK-222
title: >-
  projections: structured MCP/REPL/BDD errors and model cross-surface
  conformance
status: Done
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T22:26:00Z'
labels:
  - model
  - mcp
  - repl
  - bdd
  - feature
milestone: m-19
dependencies:
  - TASK-218
  - TASK-219
  - TASK-220
  - TASK-221
ordinal: 222000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Finish error projection beyond HTTP/Lua per ADR-0036/doc-15: model/mcp returns structured tool error content from canonical ErrorEnvelope (code/kind/message/fields/attrs) rather than raw Go error strings; REPL/BDD surface canonical code/kind/message/fields/attrs (traceback/cause to logs/diagnostics) without crashing; model/action dispatcher errors preserve canonical metadata across HTTP/Lua/MCP/CLI; add cross-projection conformance tests for validation/not-found/conflict/readonly/transient/relations/hooks/transactions/policy-denial shapes. CLI keeps bubbling (deferred rendering/exit codes); events/actors remain out of scope.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 model/mcp tool errors use canonical structured envelope code/kind/message/fields/public attrs and are exercised in black-box tests; raw Go error strings are not the primary MCP error contract.
- [x] #2 REPL and BDD render canonical errors with code/kind/message/fields/attrs while preserving traceback/diagnostic logging; hooks/commands/steps fail safely without crashing UI or test process.
- [x] #3 Model action dispatcher/projections preserve canonical errors and model/action context; cross-projection conformance tests cover validation, not-found, conflict, readonly/transient/relations, hook/transaction failures, and policy-denial shapes across HTTP/Lua/MCP/CLI (CLI bubbling acceptable).
- [x] #4 Compatibility/existing behavior remains (RFC 9457 fields, Lua error tables, BDD failures, REPL transcripts); docs/reference for projections updated.
- [x] #5 No new dependencies beyond existing transport libs; gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add canonical structured error projection helper in repl + render compact code/kind/message/fields/attrs, structured Result/CommandResult/HookEvent metadata, panic-safe commands/keymaps/hooks/evaluators, and full local logging in repl/lua + lua/repl.
2. Project model/mcp tool failures to structured ErrorEnvelope content/structured content with IsError, canonical bind/encode/panic errors, and model/action context; add black-box tests/fixtures.
3. Surface canonical fields/attrs/model-action context through lua ErrorInfo for model actions, REPL/BDD failure reports, and fix adapter drift; add black-box tests.
4. Add model cross-projection conformance tests/fixtures covering validation, not-found, conflict, readonly/transient/relations, hook/transaction failures, and policy denial across HTTP/Lua/MCP/CLI.
5. Update focused docs/wiki references and package docs; run gofmt/build/vet/race/arch/lint/lua-check/man-check/docs-site; independent reviewer; AC checkoff; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented TASK-222 structured projection errors and model cross-surface conformance.

MCP: model/mcp tool failures now return IsError=true results via mcp.NewToolResultStructured with the wire-safe ErrorEnvelope Map plus model/action context; text content is the equivalent JSON fallback. Bind failures normalize to invalid_argument, encode failures to generic internal, plain errors and recovered action panics to generic internal without leaking causes/stacks; added black-box errors_test.go + fixtures helper coverage for validation/not-found/conflict/custom/hook/policy/bind/plain/panic/raw client shape.

REPL/BDD: added repl.ErrorView/ErrorViewOf/FormatError and structured Result.Error/CommandResult.Error/HookEvent.Error/Model.LastError while preserving legacy Err text transcripts; compact display of code/kind/message/fields/attrs/details/model/action. Panicking Go commands/keymaps/hooks/evaluators recovered into canonical internal views; repl/lua and lua/repl render compact metadata and log full report/cause/fields/attrs/traceback locally. BDD step failures report canonical code/kind/message, fields, attrs, details, step expression and local traceback; structured Lua error tables flow through unchanged. Added repl/errors_test.go, extended repl/lua safety/evaluator tests and bdd/lua safety tests.

Model conformance: hex/lua ErrorInfo now carries model/action context locally and adds public model/action attrs to Lua error tables without changing the fixed Lua module shape; model/lua fixtures assert structured metadata. Added model/conformance_test.go with embedded testdata/conformance fixtures proving HTTP/Lua/MCP/CLI agreement on validation, not-found, conflict, hook failure, transaction failure, policy denial, and readonly/transient/relations projection.

Docs: updated CONTEXT, package docs, and wiki references for errors/repl/repl-hooks/lua runtime/mcp/model/model-mcp/model-lua/model-cli/bdd-lua. Architecture tests updated to allow repl core importing hex/errors (canonical foundation) and model/mcp importing hex/errors; no new dependencies.

Evidence: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... (122 packages ok), go test -run ^TestArchitecture_ ./..., golangci-lint run ./... (0 issues), just lua-check, just man-check, just examples, just docs-site. Independent reviewer round 1: 5/5 ACs PASS, 0 blocking findings; non-blocking cleanup applied and gates re-run.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: model/mcp structured tool error envelope + model/action context and panic/bind normalization; repl canonical ErrorView/structured metadata/panic-safe commands keymaps hooks evaluators; repl/lua + lua/repl compact transcript with full local report logging; bdd/lua fields/attrs/details failure diagnostics; hex/lua model/action context in public Lua attrs; model/conformance_test.go cross-projection suite for validation, not-found, conflict, readonly/transient/relations, hook/transaction failures, and policy denial across HTTP/Lua/MCP/CLI; focused docs/wiki and package docs.
Why: ADR-0036/doc-15 require MCP/REPL/BDD projections to consume the canonical error envelope and model action context consistently without leaking causes/stacks or crashing boundaries.
Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... (122 packages), architecture tests, golangci-lint 0 issues, just lua-check, just man-check, just examples, just docs-site.
Risks/notes: CLI continues bubbling *model.Error; Lua error table fixed shape unchanged (model/action carried in public attrs + message); full log/telemetry error reporter/reference sweep remains TASK-223.
<!-- SECTION:FINAL_SUMMARY:END -->
