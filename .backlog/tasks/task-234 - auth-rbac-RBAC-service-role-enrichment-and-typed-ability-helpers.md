---
id: TASK-234
title: 'auth/rbac: RBAC service, role enrichment, and typed ability helpers'
status: To Do
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-19T03:00:00Z'
labels:
  - auth
  - policy
  - security
  - feature
milestone: m-21
dependencies:
  - TASK-233
ordinal: 234000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/auth/rbac core per ADR-0037/doc-16 §6.2/6.3: optional managed RBAC service over hex/policy/Casbin Enforcer (no new wrapper) exposing AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize with resource/action pairs, explicit wildcard/effect rules, role hierarchy if supported by model, canonical forbidden/invalid errors and safe attrs; role enrichment helper/loader so Principal.Roles can be populated from RBAC when enabled; typed ability helpers for CollectionAbilities/ResourceAbilities/named abilities (rbac.Authorize/Require/etc) honoring locked Option A: auth.Authorizer/typed abilities remain the single enforcement spine, ownership/domain checks stay in Go, RBAC never bypasses/replaces Authorizer; single role source (no user.roles). Core must not import web/session/model/provider/generator; use auth/policy/errors/db-free interfaces. Add black-box tests for roles/permissions/grants/revokes/wildcards/role hierarchy/deny/default deny/canonical errors, enrichment, ability helper integration with principal/collection/resource/named checks, concurrency/race, architecture boundaries, docs/package docs. Do NOT implement provider/scaffold (TASK-235/236).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/auth/rbac provides a concurrency-safe RBAC service over hex/policy/Casbin Enforcer with AssignRole/RemoveRole/Grant/Revoke/Roles/Permissions/Allows/Authorize; resource/action pairs, wildcard/effect handling, and deterministic validation; no duplicate Casbin wrapper/HRN/registry.
- [ ] #2 Role enrichment/loading populates Principal.Roles from RBAC when enabled; typed ability helpers (Authorize/Require/collection/resource/named) implement Option A: typed auth.Authorizer abilities are the single enforcement spine, ownership/domain checks stay in Go, RBAC answers permission grants and never bypasses/replaces auth.Authorizer; missing/denied → canonical forbidden/unauthorized.
- [ ] #3 Single role source: RBAC roles/permissions are authoritative when enabled; no generated/required user.roles or user_roles table; custom claims remain the non-RBAC path; helper APIs are usable by collection/resource/named abilities with safe metadata/no policy leaks.
- [ ] #4 Black-box tests cover role/permission CRUD, wildcard/effect/role hierarchy, default deny, Allow/Authorize helpers, enrichment, collection/resource/named integration with auth.Authorizer, concurrency/race, canonical errors, architecture boundaries; docs updated.
- [ ] #5 No new dependencies beyond existing policy/Casbin; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design RBAC service/error/role-enrichment/ability-helper APIs over hex/policy Enforcer. 2. Implement role/permission operations, wildcard/effect/role hierarchy, enrichment and Option A policy helpers. 3. Add black-box tests/docs and run gates/review/commit.
<!-- SECTION:PLAN:END -->
