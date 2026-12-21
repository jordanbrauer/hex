---
id: TASK-234
title: 'auth/rbac: RBAC service, role enrichment, and typed ability helpers'
status: Done
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - auth
  - policy
  - security
  - feature
milestone: m-21
dependencies:
  - TASK-233
references:
  - decision-30
ordinal: 234000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/auth/rbac core per ADR-0037/doc-16 §6.2/6.3: optional managed RBAC service over hex/policy/Casbin Enforcer (no new wrapper) exposing AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize with resource/action pairs, explicit wildcard/effect rules, role hierarchy if supported by model, canonical forbidden/invalid errors and safe attrs; role enrichment helper/loader so Principal.Roles can be populated from RBAC when enabled; typed ability helpers for CollectionAbilities/ResourceAbilities/named abilities (rbac.Authorize/Require/etc) honoring locked Option A: auth.Authorizer/typed abilities remain the single enforcement spine, ownership/domain checks stay in Go, RBAC never bypasses/replaces Authorizer; single role source (no user.roles). Core must not import web/session/model/provider/generator; use auth/policy/errors/db-free interfaces. Add black-box tests for roles/permissions/grants/revokes/wildcards/role hierarchy/deny/default deny/canonical errors, enrichment, ability helper integration with principal/collection/resource/named checks, concurrency/race, architecture boundaries, docs/package docs. Do NOT implement provider/scaffold (TASK-235/236).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/auth/rbac provides a concurrency-safe RBAC service over hex/policy/Casbin Enforcer with AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize; resource/action pairs, wildcard/effect handling, and deterministic validation; no duplicate Casbin wrapper/HRN/registry.
- [x] #2 Role enrichment/loading populates Principal.Roles from RBAC when enabled; typed ability helpers (Authorize/Require/collection/resource/named) implement Option A: typed auth.Authorizer abilities are the single enforcement spine, ownership/domain checks stay in Go, RBAC answers permission grants and never bypasses/replaces auth.Authorizer; missing/denied → canonical forbidden/unauthorized.
- [x] #3 Single role source: RBAC roles/permissions are authoritative when enabled; no generated/required user.roles or user_roles table; custom claims remain the non-RBAC path; helper APIs are usable by collection/resource/named abilities with safe metadata/no policy leaks.
- [x] #4 Black-box tests cover role/permission CRUD, wildcard/effect/role hierarchy, default deny, Allow/Authorize helpers, enrichment, collection/resource/named integration with auth.Authorizer, concurrency/race, canonical errors, architecture boundaries; docs updated.
- [x] #5 No new dependencies beyond existing policy/Casbin; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define hex/auth/rbac canonical model + Enforcer constructor, Service API (AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize), validation and canonical errors over hex/policy.
2. Add role Enricher (RBAC-authoritative Principal.Roles) and Option A ability helpers (Allow/Collection/Resource/Named/Authorize/Require) with context Service binding and safe deny metadata.
3. Add black-box tests/fixtures: role/permission CRUD, wildcards/effects/role hierarchy/cycles, default deny, helpers + auth.Authorizer collection/resource/named integration, enrichment/single-role-source, concurrency/race, canonical errors/no leaks, architecture boundary.
4. Update reference docs (auth/policy) and package docs; run gates (gofmt/build/vet/test -race/man-check/lua-check) + independent review + one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/auth/rbac over existing hex/policy/Casbin Enforcer: default embedded RBAC model (4-token p with allow/deny effect + deny precedence, wildcard resource/action matcher, g role hierarchy), NewEnforcer/New with model-shape validation, concurrency-safe Service (AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize) with deterministic validation/sorting, cycle/self-assignment guards, and canonical ErrInvalid/ErrPolicy with safe action/resource deny attrs (no role/subject/effect leaks). Added Enricher replacing Principal.Roles with authoritative RBAC effective roles (stale custom claims cleared, attrs/ID preserved, anonymous cleared) while non-RBAC custom claims stay unchanged. Added Option A helpers WithService/ServiceFrom, Allow/Collection/Resource/Named, Authorize/Require: auth.Authorizer remains sole enforcement spine, ownership checks stay Go, missing ability/Authorizer/Service fails closed, unauthenticated -> unauthorized, denied -> forbidden. Black-box rbac_test covers CRUD/validation/hierarchy/cycles/wildcards/effects/default deny/canonical errors/safe attrs/enrichment/authorizer collection-resource-named integration/concurrency-race and architecture import boundary; fixtures under testdata embedded. Updated reference/auth.md, reference/policy.md, README matrix, doc-1 table. No provider/scaffold/generator changes; no new deps.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/auth/rbac core with embedded default RBAC model, Service over hex/policy Enforcer, role Enricher, Option A ability helpers, black-box tests/fixtures, architecture boundary test, and docs/reference updates. Why: m-21 managed RBAC core per ADR-0037/doc-16 §6.2/6.3 before provider/scaffold tasks. Verification: gofmt -l . clean, go build ./..., go vet ./..., golangci-lint run ./... (0 issues), go test -race -count=1 ./auth/... ./policy/..., go test -race -count=1 ./... (no flake), just arch, just man-check, just lua-check. Risks: role hierarchy ships via Casbin g groups; doc-16 §13 deferred wording can be clarified in TASK-237 docs audit; provider lifecycle/config/scaffold intentionally left to TASK-235/236.
<!-- SECTION:FINAL_SUMMARY:END -->
