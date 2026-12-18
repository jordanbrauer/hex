---
id: TASK-227
title: 'auth: core Principal, context, provider ports, abilities/policies, and helpers'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
labels:
  - auth
  - core
  - security
  - feature
milestone: m-20
dependencies: []
ordinal: 227000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build transport-free hex/auth core per ADR-0037/doc-16: immutable Principal (ID/Kind/Roles/Attributes) and kinds user/service/system/anonymous, context With/From helpers, generic UserProvider[T] FindByID and PasswordProvider[T] Authenticate/SetPasswordHash ports + Credentials, system/anonymous constructors, typed split collection/resource abilities (CollectionAbilities[T] viewAny/create with no resource; ResourceAbilities[T] view/update/delete/custom with *T) and named abilities, Authorizer/policy evaluation/default deny when enabled, Check/Allows/Can/Require helper semantics, auth.Deny -> canonical forbidden with safe attrs, auth.User[T] context retrieval, no HRN/resource registry/nil-resource callbacks. Core imports only stdlib/hex/errors (no web/session/model/lua/provider/config). Add black-box tests for context/principal/split abilities/named abilities/401-403 ordering/deny/immutability/concurrency/architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/auth core defines immutable Principal/Kind/context helpers, system/anonymous principals, generic UserProvider[T]/PasswordProvider[T]/Credentials ports, and auth.User[T] typed context retrieval without transport/model/provider imports.
- [ ] #2 Typed CollectionAbilities[T] and ResourceAbilities[T] plus named abilities evaluate default-deny policy decisions (collection actions receive no resource; resource actions receive *T; no nil-resource callbacks); Check/Allows/Can/Require distinguish missing auth (unauthorized) from denied (forbidden) and auth.Deny returns canonical forbidden with safe action/resource attrs.
- [ ] #3 Role helpers/attribute checks work against Principal claims; resource-loading/404-before-403 guidance is documented; no AuthRoles() user interface, no HRN/resource registry, no global mutable facade; tests use fake providers/principals with no DB.
- [ ] #4 Black-box tests cover context/principal immutability/concurrency, collection/resource/named rules/ownership predicates, default deny, 401/403/404 ordering, Deny metadata, generic User[T] retrieval, and architecture boundaries; package docs updated.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define Principal/Kind/context + provider ports and typed User[T] context box. 2. Implement split collection/resource abilities/named abilities/evaluator/Check/Allows/Deny/Require semantics and system/anonymous. 3. Add tests and package docs; gates/review/commit.
<!-- SECTION:PLAN:END -->
