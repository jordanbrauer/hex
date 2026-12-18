---
id: TASK-229
title: >-
  authz integration: model action abilities, route Can guard, and ownership
  conformance
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:38:00Z'
labels:
  - auth
  - model
  - http
  - security
  - feature
milestone: m-20
dependencies:
  - TASK-227
  - TASK-228
ordinal: 229000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Integrate typed authz with models/routes per ADR-0037/doc-16: model action mapping (index→viewAny, show→view, store→create, update→update, destroy→delete, custom action name), dispatcher policy seam integration with auth.Check/Principal defaults (default deny when authz enabled; no policy -> deny), route auth.Can middleware resolving resource before ownership check (missing resource 404 before denied 403), named ability route/controller helpers, canonical forbidden attrs/audit metadata. Keep policies typed Go Abilities[T], no HRN; ownership/tenant rules in Go; add cross-surface/model conformance tests for allow/deny/not-found/validation/403/401 across HTTP/model/Lua/MCP/CLI bubbling, plus extension/contract tests ensuring authz core stays transport-free. Update docs/model/HTTP authz references.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Model actions map to registered auth.Abilities[T] by convention incl custom actions; missing ability denies when authz enabled; instance/ownership checks authorize after resource load with 404-before-403 ordering and no policy leak.
- [ ] #2 Route auth.Can middleware and controller helpers (Check/Allows/Deny) use the same registered abilities; named standalone abilities work without a resource; system/anonymous/cli/REPL behavior documented.
- [ ] #3 Canonical forbidden errors include safe action/resource metadata and flow through shared web/errors/reporting boundaries; model/Lua/MCP/CLI projections preserve error semantics (CLI bubbling acceptable).
- [ ] #4 Black-box conformance tests cover validation, not-found, conflict, readonly/transient/relations, hooks/transactions, allow/deny/ownership/tenant, default deny, and 401/403/404 ordering across model projections; architecture boundaries hold.
- [ ] #5 No HRN/resource registry added; no new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Map model actions to auth abilities and wire dispatcher/policy integration. 2. Add route Can/controller helpers and resource-load authorization ordering. 3. Add conformance tests/docs; run gates/review/commit.
<!-- SECTION:PLAN:END -->
