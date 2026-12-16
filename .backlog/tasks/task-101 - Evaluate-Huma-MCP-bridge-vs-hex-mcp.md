---
id: TASK-101
title: 'model: expose selected model actions through hex/mcp'
status: Done
assignee: []
created_date: '2026-12-07T00:12:00Z'
updated_date: '2026-12-16T23:19:00Z'
labels:
  - mcp
  - model
  - feature
milestone: m-14
dependencies: []
ordinal: 101000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Replace the old Huma MCP bridge evaluation with the model-first MCP projection: register selected model actions from the cached model/action schema as tools on the existing hex/mcp server (mcp-go), executing the same Go action dispatcher directly. Support tool selection/visibility, schema metadata, errors, and coexistence with existing custom/site tools. No huma/mcp or external bridge dependency.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Selected model actions register as MCP tools on hex/mcp with input schemas derived from model/action metadata.
- [x] #2 MCP tool calls execute the same Go action dispatcher directly, with consistent error propagation; no internal HTTP round trip or external MCP bridge.
- [x] #3 Existing custom/site MCP tools/resources coexist and existing mcp tests remain green.
- [x] #4 Black-box tests cover registration, schema, invocation, errors, and coexistence; provider/config docs are updated if needed.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add package model/mcp (modelmcp) with Adapter/Options/New/Mount over the existing hex/mcp server escape hatch, deriving tool names/descriptions/input schemas from cached model/action metadata and httpx tags, with model+action selection filtering.
2. Bind MCP tool arguments into typed model/custom inputs and invoke the shared model.Dispatcher directly; map bind/validation/model errors to MCP tool errors and JSON outputs for success.
3. Ensure package-only wiring composes with mcp.Server custom/site tools/resources and architecture coupling check (no transport/provider import).
4. Add black-box tests in model/mcp with testdata fixtures: registration/schema, selection/disabled actions, invocation success, validation/typed errors, hooks/transactions/policy via fake repo, coexistence, no HTTP bridge/dependency, architecture.
5. Verify gofmt/build/vet/race/arch/lint, independent review, check ACs, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Supersedes the former huma/mcp evaluation per ADR-0029/doc-13 and owner decision 2026-12-16: expose model actions directly through hex/mcp; do not add Huma or huma/mcp.

Implemented package-only MCP model projection in hex/model/mcp (package modelmcp) with ADR-0031. Adapter.Options supports shared Dispatcher, Models/Actions selection, and per-model/action ToolNames overrides; default tool names are <snake_model>_<action>. Mount accepts any MCP() *server.MCPServer (satisfied by *mcp.Server without importing hex/mcp), refuses to replace existing tools, and registers atomically. Input schemas/descriptions derive from cached ModelSchema/Action metadata plus httpx/validate tags (index limit/offset, show/destroy primary, store/update writable visible fields, custom struct inputs flattened with httpx names/visibility and location prefixes stripped; hidden/readonly/transient/relation fields excluded). Tool calls bind typed input and invoke the shared model.Dispatcher directly; bind/validation/typed model errors become MCP tool errors (IsError), successes encode via httpx names/visibility. Existing custom/site tools and resources coexist untouched. No new provider/config (documented in ADR-0031: apps wire in their own Boot after model/mcp providers register). Tests are black-box modelmcp_test using embedded testdata fixtures, covering metadata/schema, disabled/unselected/overridden actions, success/validation/typed/bind errors, shared dispatcher interceptor, hooks/transactions/policy with fake repos, coexistence/collision refusal, no HTTP/Huma/bridge imports or deps, and repo architecture check. Evidence: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./...; just lint (0 issues); just arch; independent reviewer 4/4 ACs PASS, 0 blocking findings. Left docs/wiki and user-facing model docs/CONTEXT to TASK-196 per scope.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/model/mcp package (Adapter/Options/New/Mount, metadata-derived MCP tool schemas/binding/encoding, tests with embedded testdata fixtures), ADR-0031, and ADR-0029 package roster line. Why: project selected/enabled model actions directly onto the existing hex/mcp server through the shared model.Dispatcher without an HTTP round trip, Huma, or an external bridge, while preserving custom/site tool coexistence. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., just lint (0 issues), just arch; independent review 4/4 ACs PASS, 0 blocking findings. Risks: custom action annotation hints are conservative (non-readonly/non-destructive); custom scalar inputs use a single 'value' property; package-only adapter requires app-provider Boot wiring (documented).
<!-- SECTION:FINAL_SUMMARY:END -->
