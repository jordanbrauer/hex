---
id: TASK-190
title: 'model: add default action dispatch, repository ports, validation, and errors'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T22:30:00Z'
labels:
  - model
  - feature
milestone: m-14
dependencies:
  - TASK-189
ordinal: 190000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement model actions: default index/show/store/update/destroy (not enforced), model.Define options to whitelist/disable/rename/add actions, repository port conventions and fail-fast capability checks, schema/validate-tag validation before writes, shared typed model errors mapped to hex/errors/RFC 9457 semantics, and the action dispatcher used by every surface adapter. Custom actions are Go-first.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 model.Define[T]() registers the default Laravel-style actions index/show/store/update/destroy without requiring a descriptor; options OnlyActions, DisableActions, WithoutDefaultActions/WithoutCRUD, WithAction, and WithTable/naming overrides work and preserve non-enforced semantics.
- [x] #2 Repository port conventions support default CRUD handlers; missing port capabilities fail fast at model registration instead of silently dropping actions; custom Go actions can be added/replaced with typed input/output and metadata.
- [x] #3 Action inputs are validated from model/validate tags before write transactions; validation errors use the shared model/hex errors taxonomy and carry structured field errors suitable for RFC 9457 problem+json mapping.
- [x] #4 A transport-neutral action dispatcher accepts action name + input context, invokes validation/handler boundary, and returns typed output/errors; adapters do not reimplement business logic.
- [x] #5 Black-box tests cover defaults, action options/disable/rename/add, repository capability failures, validation errors, custom actions, and error taxonomy; no transport/provider imports in model core.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add action metadata, options (OnlyActions/DisableActions/WithoutDefaultActions/WithoutCRUD/WithAction), and default CRUD wiring on model.Define/ModelSchema.
2. Define repository port capability contracts and fail-fast registration checks via WithRepository.
3. Add structured model/action errors wrapping hex/errors codes with validation field details/RFC 9457-ready data.
4. Implement validate-tag input validation before action execution and transport-neutral Dispatcher.Invoke/InvokeAs with interceptor seam.
5. Add black-box tests + testdata fixtures for defaults/options/repo capabilities/validation/errors/custom actions/dispatcher and architecture imports; run gofmt/vet/build/race/lint/arch.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented model action metadata/dispatch, default CRUD actions and options, repository port capability contracts/checks, validate-tag action input validation, structured model/errors taxonomy, and transport-neutral Dispatcher.Invoke/InvokeAs with interceptor seam.

Key decisions/evidence: Define[T]() registers index/show/store/update/destroy by default; OnlyActions, DisableActions, WithoutDefaultActions/WithoutCRUD, WithAction (typed ActionSpec[In,Out], replacement/rename), and WithTable/WithCollection tested (actions fixture under testdata/actions.json). Repository capability interfaces live in model/repository.go; WithRepository attaches the domain-owned port and Catalog registration fails fast on missing/nil/wrong-signature methods for enabled defaults while custom replacements remove requirements. Validation parses existing validate tags through buildValidation per field and runs before handlers/interceptors/repository; explicit field-index paths handle nil embedded pointers and reject ambiguous promoted custom-input fields. Errors wrap hex/errors codes via *model.Error with Model/Action context, clone-safe Fields(), and JSON-ready Data() for RFC 9457 mapping. Dispatcher resolves model/action, coerces typed inputs, validates, wraps handler/repo errors preserving hex codes, and exposes Action.Transactional/Kind plus Interceptor/ActionCall as TASK-191 seam. No HTTP/Lua/CLI/MCP/generator/provider-adapter imports in model core.

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... (all packages); go test -race -count=1 ./model/...; just lint (0 issues); just arch. Independent reviewer round 2: 5/5 ACs PASS, 0 blocking findings, after fixing round 1 validation embedded-pointer/ambiguous-field blockers.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added action metadata/options/default CRUD wiring (model/actions.go, repository.go), per-field input validation (action_validation.go, field_validation.go), structured model errors (errors.go), and transport-neutral dispatcher + interceptor seam (dispatcher.go); extended definition/schema/reflection and added black-box tests/fixtures across model/ and model/testdata/. Why: delivers ADR-0029/TASK-190 model action runtime, repository capability fail-fast checks, validation/error taxonomy, and shared dispatch surface for later adapters while leaving transactions/hooks to TASK-191. Verification: gofmt clean, go build, go vet, go test -race ./... (all packages), just lint 0 issues, just arch pass; independent review 5/5 ACs PASS, 0 blockers. Risks: ModelSchema.ValidationShape() retains TASK-189 zog StructSchema behavior for adapter parse/validate on nil embedded pointers (action dispatch is path-safe); transaction/capability wiring for repo access remains for TASK-191.
<!-- SECTION:FINAL_SUMMARY:END -->
