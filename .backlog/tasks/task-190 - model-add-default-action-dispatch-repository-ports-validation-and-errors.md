---
id: TASK-190
title: 'model: add default action dispatch, repository ports, validation, and errors'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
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
- [ ] #1 model.Define[T]() registers the default Laravel-style actions index/show/store/update/destroy without requiring a descriptor; options OnlyActions, DisableActions, WithoutDefaultActions/WithoutCRUD, WithAction, and WithTable/naming overrides work and preserve non-enforced semantics.
- [ ] #2 Repository port conventions support default CRUD handlers; missing port capabilities fail fast at model registration instead of silently dropping actions; custom Go actions can be added/replaced with typed input/output and metadata.
- [ ] #3 Action inputs are validated from model/validate tags before write transactions; validation errors use the shared model/hex errors taxonomy and carry structured field errors suitable for RFC 9457 problem+json mapping.
- [ ] #4 A transport-neutral action dispatcher accepts action name + input context, invokes validation/handler boundary, and returns typed output/errors; adapters do not reimplement business logic.
- [ ] #5 Black-box tests cover defaults, action options/disable/rename/add, repository capability failures, validation errors, custom actions, and error taxonomy; no transport/provider imports in model core.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define action metadata/dispatcher and typed action options on model.Define. 2. Implement default CRUD handlers against repository port conventions and fail-fast registration checks. 3. Wire validate-tag parsing/validation and shared errors. 4. Add custom action descriptor support and tests. 5. Verify architecture boundaries.
<!-- SECTION:PLAN:END -->
