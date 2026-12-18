---
id: TASK-229
title: >-
  authz integration: model action abilities, route Can guard, and ownership
  conformance
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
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
Integrate typed authz with models/routes per ADR-0037/doc-16: split model action mapping (CollectionAbilities for index→viewAny/store→create with no resource; ResourceAbilities for show→view/update/destroy/custom with loaded *T), default deny when authz enabled, resource-loading controllers/auth.Can middleware that load the model before instance ownership checks (missing resource 404 before denied 403; dispatcher never fetches resources for ownership policy), named ability route/controller helpers, canonical forbidden attrs/audit metadata. Keep policies typed Go abilities, no HRN, ownership/tenant rules in Go; avoid double/contradictory checks; add conformance tests for allow/deny/not-found/validation/403/401 across model projections (HTTP/model/Lua/MCP/CLI bubbling), plus boundaries. Update docs/model/HTTP authz references.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Model actions map to split collection/resource auth abilities by convention incl custom actions; missing ability denies when authz enabled; collection actions have no resource; resource actions receive loaded *T.
- [ ] #2 Resource-loading controllers and route auth.Can middleware load the resource before ownership authorization with 404-before-403 ordering and no policy leak; dispatcher never fetches for ownership and does not double-check/contradict controller decisions; named standalone abilities work without a resource.
- [ ] #3 Canonical forbidden errors include safe action/resource metadata and flow through shared web/errors/reporting boundaries; model/Lua/MCP/CLI projections preserve error semantics (CLI bubbling acceptable); system/anonymous/CLI/REPL behavior documented.
- [ ] #4 Black-box conformance tests cover validation, not-found, conflict, readonly/transient/relations, hooks/transactions, allow/deny/ownership/tenant, default deny, and 401/403/404 ordering across model projections; architecture boundaries hold.
- [ ] #5 No HRN/resource registry added; no new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Map collection/resource model actions to split auth abilities and wire dispatcher collection/metadata integration. 2. Add resource-loading route Can/controller helpers and 404-before-403 ordering. 3. Add conformance tests/docs; run gates/review/commit.
<!-- SECTION:PLAN:END -->
