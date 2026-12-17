---
id: TASK-222
title: >-
  projections: structured MCP/REPL/BDD errors and model cross-surface
  conformance
status: To Do
assignee: []
created_date: '2026-12-17T20:33:00Z'
updated_date: '2026-12-17T20:33:00Z'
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
- [ ] #1 model/mcp tool errors use canonical structured envelope code/kind/message/fields/public attrs and are exercised in black-box tests; raw Go error strings are not the primary MCP error contract.
- [ ] #2 REPL and BDD render canonical errors with code/kind/message/fields/attrs while preserving traceback/diagnostic logging; hooks/commands/steps fail safely without crashing UI or test process.
- [ ] #3 Model action dispatcher/projections preserve canonical errors and model/action context; cross-projection conformance tests cover validation, not-found, conflict, readonly/transient/relations, hook/transaction failures, and policy-denial shapes across HTTP/Lua/MCP/CLI (CLI bubbling acceptable).
- [ ] #4 Compatibility/existing behavior remains (RFC 9457 fields, Lua error tables, BDD failures, REPL transcripts); docs/reference for projections updated.
- [ ] #5 No new dependencies beyond existing transport libs; gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Update model/mcp error projection to structured envelope and add tests. 2. Update REPL/BDD rendering/diagnostics for canonical errors. 3. Add cross-projection model/action conformance fixtures/tests and fix any drift in adapters. 4. Update focused docs and run gates, review, commit.
<!-- SECTION:PLAN:END -->
