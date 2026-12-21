---
id: TASK-227
title: 'auth: core Principal, context, provider ports, abilities/policies, and helpers'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - auth
  - core
  - security
  - feature
milestone: m-20
dependencies: []
references:
  - decision-30
ordinal: 227000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build transport-free hex/auth core per ADR-0037/doc-16: immutable Principal (ID/Kind/Roles/Attributes) and kinds user/service/system/anonymous, context With/From helpers, generic UserProvider[T] FindByID and PasswordProvider[T] Authenticate/SetPasswordHash ports + Credentials, system/anonymous constructors, typed split collection/resource abilities (CollectionAbilities[T] viewAny/create with no resource; ResourceAbilities[T] view/update/delete/custom with *T) and named abilities, Authorizer/policy evaluation/default deny when enabled, Check/Allows/Can/Require helper semantics, auth.Deny -> canonical forbidden with safe attrs, auth.User[T] context retrieval, no HRN/resource registry/nil-resource callbacks. Core imports only stdlib/hex/errors (no web/session/model/lua/provider/config). Add black-box tests for context/principal/split abilities/named abilities/401-403 ordering/deny/immutability/concurrency/architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/auth core defines immutable Principal/Kind/context helpers, system/anonymous principals, generic UserProvider[T]/PasswordProvider[T]/Credentials ports, and auth.User[T] typed context retrieval without transport/model/provider imports.
- [x] #2 Typed CollectionAbilities[T] and ResourceAbilities[T] plus named abilities evaluate default-deny policy decisions (collection actions receive no resource; resource actions receive *T; no nil-resource callbacks); Check/Allows/Can/Require distinguish missing auth (unauthorized) from denied (forbidden) and auth.Deny returns canonical forbidden with safe action/resource attrs.
- [x] #3 Role helpers/attribute checks work against Principal claims; resource-loading/404-before-403 guidance is documented; no AuthRoles() user interface, no HRN/resource registry, no global mutable facade; tests use fake providers/principals with no DB.
- [x] #4 Black-box tests cover context/principal immutability/concurrency, collection/resource/named rules/ownership predicates, default deny, 401/403/404 ordering, Deny metadata, generic User[T] retrieval, and architecture boundaries; package docs updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define Principal/Kind/context (WithPrincipal/PrincipalFrom, WithUser/User[T], authorizer context), provider ports, and Credentials in hex/auth with stdlib+hex/errors only.
2. Implement split CollectionAbilities/ResourceAbilities, named abilities via immutable Authorizer options (Define/Collection/Resource), default deny, Check/Allows/Can/Require helpers, and canonical Deny metadata.
3. Add black-box tests for principal/context immutability/concurrency, providers, split/named policies, ownership, default deny, 401/403/404 guidance, Deny metadata, and architecture boundaries.
4. Update package docs, docs/wiki auth reference/guide, README/CONTEXT/doc-1 registry entries; run gofmt/build/vet/race/arch/lint/man/lua/docs-site; independent review; commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented transport-free hex/auth core: immutable Principal/Kind with defensive copies and role/attribute helpers, System/Anonymous constructors, WithPrincipal/PrincipalFrom, typed WithUser/User[T], WithAuthorizer/AuthorizerFrom; generic UserProvider[T]/PasswordProvider[T] ports and redacted Credentials (String/GoString/Format/MarshalJSON); split CollectionAbilities[T] (no resource) and ResourceAbilities[T] (loaded *T, nil rejected before callback) plus named Define abilities; immutable concurrency-safe Authorizer with default deny (including fail-closed missing authorizer); AnyRole/AllRoles/Authenticated/Allow/HasAttribute/AttributeEquals helpers; Check/Can/Allows/CheckCollection/AllowsCollection/CheckNamed/AllowsNamed/Require with canonical 401 unauthorized vs 403 forbidden; Deny returns canonical forbidden with only action/resource_type/resource_id attrs and no policy internals; architecture boundary test (stdlib+hex/errors only); black-box tests with fake providers/principals and no DB; package docs, wiki auth reference/guide, README/CONTEXT/AGENTS/doc-1 registry entries; no new dependencies. 404-before-403 resource-loading ordering documented in package docs and wiki reference/guide; HTTP/model adapters left to TASK-228/229.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/auth core (Principal/context, provider ports/Credentials, split collection/resource/named abilities, immutable Authorizer/default-deny evaluation, checks/Require/Deny helpers) with black-box tests, architecture test, package docs, focused wiki reference/guide, and registry docs. Why: TASK-227 transport-free auth foundation per ADR-0037/doc-16. Verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race -count=1 ./..., go test -run '^TestArchitecture_' ./..., golangci-lint run ./... (0 issues), just lua-check, just man-check, just docs-site all pass. Risks/notes: guards/session/basic/file providers and HTTP middleware (TASK-228), model/route authz integration (TASK-229), generators (TASK-230/231), and docs/security audit (TASK-232) remain out of scope; Credentials JSON/format/log redaction covered; core checks fail closed without an installed Authorizer.
<!-- SECTION:FINAL_SUMMARY:END -->
