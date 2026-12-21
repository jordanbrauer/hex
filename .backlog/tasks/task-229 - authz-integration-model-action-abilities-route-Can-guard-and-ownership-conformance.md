---
id: TASK-229
title: >-
  authz integration: model action abilities, route Can guard, and ownership
  conformance
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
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
references:
  - decision-30
ordinal: 229000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Integrate typed authz with models/routes per ADR-0037/doc-16: split model action mapping (CollectionAbilities for index→viewAny/store→create with no resource; ResourceAbilities for show→view/update/destroy/custom with loaded *T), default deny when authz enabled, resource-loading controllers/auth.Can middleware that load the model before instance ownership checks (missing resource 404 before denied 403; dispatcher never fetches resources for ownership policy), named ability route/controller helpers, canonical forbidden attrs/audit metadata. Keep policies typed Go abilities, no HRN, ownership/tenant rules in Go; avoid double/contradictory checks; add conformance tests for allow/deny/not-found/validation/403/401 across model projections (HTTP/model/Lua/MCP/CLI bubbling), plus boundaries. Update docs/model/HTTP authz references.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Model actions map to split collection/resource auth abilities by convention incl custom actions; missing ability denies when authz enabled; collection actions have no resource; resource actions receive loaded *T.
- [x] #2 Resource-loading controllers and route auth.Can middleware load the resource before ownership authorization with 404-before-403 ordering and no policy leak; dispatcher never fetches for ownership and does not double-check/contradict controller decisions; named standalone abilities work without a resource.
- [x] #3 Canonical forbidden errors include safe action/resource metadata and flow through shared web/errors/reporting boundaries; model/Lua/MCP/CLI projections preserve error semantics (CLI bubbling acceptable); system/anonymous/CLI/REPL behavior documented.
- [x] #4 Black-box conformance tests cover validation, not-found, conflict, readonly/transient/relations, hooks/transactions, allow/deny/ownership/tenant, default deny, and 401/403/404 ordering across model projections; architecture boundaries hold.
- [x] #5 No HRN/resource registry added; no new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add model/authz adapter: split action binding map (index→viewAny/store→create collection; show→view/update→update/destroy→delete/custom resource by name), overrides for collection/named custom actions, model.Policy checks for collection/named abilities, anonymous/missing-resource-ability default deny with safe attrs, deferred resource checks (no fetch/double-check). Add auth Authorizer ability-presence helpers.
2. Add auth/http route Can[T] resource-loader middleware (load → 404 before authz; 401/403 canonical; loaded resource context accessor) and CanNamed standalone middleware.
3. Add Lua adapter Context option (and provider field) so auth principal/authorizer context reaches dispatcher; fix/verify error metadata projection for auth forbidden attrs.
4. Add black-box unit/architecture tests for model/authz and auth/http Can, plus cross-projection authz conformance tests (allow/deny/tenant/default deny/anonymous/ownership/401-403-404) across HTTP/model, Lua, MCP, CLI, dispatcher.
5. Update focused docs/wiki references (auth, authentication guide, model, model/authz, model/http, model/lua, README/AGENTS) and run gofmt/build/vet/race/arch/lint/lua/man/docs-site gates.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented model/authz adapter with split conventional action mapping (index→viewAny/store→create collection; show→view/update→update/destroy→delete/custom resource by name) and collection/named overrides; dispatcher Policy checks collection/named abilities with default deny, rejects anonymous and missing resource abilities in the dispatcher without fetching or invoking callbacks, and defers defined resource abilities to resource-loading controllers/route guards. Added auth.Authorizer Has*Ability introspection helpers and auth/http route helpers Can[T] (loader→404 before 401/403, safe canonical errors, loaded resource via ResourceFrom[T]), CanNamed, and Require. Added modellua.Options.Context and Lua provider Context forwarding so system/anonymous auth context reaches dispatches; MCP uses request context and CLI uses Cobra context. Added black-box unit, architecture, and cross-projection conformance tests covering allow/deny/tenant/default deny/system/anonymous/ownership/custom/named abilities/401-403-404 ordering/loader errors/no policy leaks/shared web reporting across HTTP+Lua+MCP+CLI+dispatcher. Updated focused wiki docs, README, AGENTS, CONTEXT, and doc-1; no HRN/registry or new dependencies.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model/authz policy adapter, auth/http Can/CanNamed/Require route guards, Lua adapter Context option/provider field, auth ability introspection helpers, black-box conformance/architecture tests, and authz/model/HTTP docs.
Why: wire typed auth.Authorizer abilities into model actions and route resource loading per ADR-0037/doc-16 with default deny, 404-before-403 ordering, no dispatcher resource fetch/double-check, and consistent canonical forbidden metadata across projections.
Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./...; go test -run ^TestArchitecture_ ./...; golangci-lint run ./... (0 issues); just lua-check; just man-check; just docs-site.
Risks: resource actions exposed on projections without controller/authhttp.Can guards are deferred by modelauthz policy (documented; restrict with Actions/WithoutCRUD/generated auth-safe models); public anonymous resource abilities allowed by a route guard would still fail closed at the dispatcher policy.
<!-- SECTION:FINAL_SUMMARY:END -->
