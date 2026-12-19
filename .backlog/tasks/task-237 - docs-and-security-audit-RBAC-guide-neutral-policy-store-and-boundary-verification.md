---
id: TASK-237
title: >-
  docs and security audit: RBAC guide, neutral policy store, and boundary
  verification
status: To Do
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-19T03:00:00Z'
labels:
  - docs
  - security
  - audit
  - rbac
milestone: m-21
dependencies:
  - TASK-236
ordinal: 237000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete docs and security audit for optional managed RBAC per ADR-0037/doc-16 §6/13: docs/wiki guide/reference covering --rbac scaffold (init --auth --rbac/make auth --rbac), neutral authz_rules store/migrations (no casbin_* schema), Casbin under hex/policy + policy/sql adapter, RBAC service API/role enrichment/Option A typed Authorizer with ownership in Go, role/permission naming/wildcards/effects, app rbac management CLI, session/basic/file guard integration/reload, no user.roles/user_roles or simple --roles path, custom provider/claims path, default deny/401-403-404, canonical errors/audit/logs/telemetry, threat model updates, upgrade/migration from custom claims to RBAC, and explicit deferred work from doc-16 §13 (role hierarchy/ABAC/tenant/list-field/cache/admin UI/Lua module, JWT/API-key/OAuth/JWKS, auth flows, browser auth tests, crypt extras, actor/queue/MCP/security events/event bus). Update CONTEXT/README/reference/threat model/TOC/search links/manpages/Lua stubs as needed; verify end-to-end generated RBAC app, policy SQL migrations, session/basic/file, CLI role operations, reload, model/HTTP/Lua/MCP/CLI authz conformance, no secret/policy leaks; audit reuse/boundaries (policy/sql, auth/rbac, auth core transport-free/no Casbin, no duplicate wrapper) and run full gates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki has complete RBAC guide/reference covering --rbac scaffold, neutral authz_rules schema/SQL adapter/Casbin boundary, service API/enrichment/Option A typed abilities/ownership, role permission naming/wildcards/effects, CLI management, session/basic/file integration/reload, no simple --roles/user.roles/user_roles, custom provider/claims path, 401/403/404/canonical errors/audit/logs, migration/upgrade notes, threat model, and explicit deferred work list.
- [ ] #2 End-to-end generated RBAC app/temp-module tests verify init --auth --rbac/make auth --rbac, neutral SQL migration/persistence, login/logout/me with role/permission allow/deny/401/403/404, CLI assign/grant/revoke/list, reload/visibility, basic/file/session guards, no --roles/user.roles/user_roles/casbin_rule schema, custom provider path, and no secret/policy leak across HTTP/Lua/MCP/CLI/model.
- [ ] #3 Reuse/boundary audit confirms policy/sql+hex/policy adapter reuses hex/db/policy, auth/rbac core avoids transport/model/provider/generator imports and no Casbin in auth core, no duplicate policy store/enforcer/wrapper/provider; architecture tests cover new packages.
- [ ] #4 CONTEXT/README/reference/TOC/search/graph links/threat model updated; docs-site/example-site/generated-app/examples checks pass; CLI manpages/Lua stubs regenerated only if needed.
- [ ] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site/example-site/examples checks pass; no new unjustified dependencies.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit RBAC implementation/docs/tests against ADR-0037/doc-16 §6/13 and threat/security checklist; fix gaps with regressions. 2. Write RBAC guide/reference/threat-model/deferred-work updates and cross-links. 3. Verify end-to-end RBAC/SQL/CLI/session/basic/file/model projections and full gates; review/commit.
<!-- SECTION:PLAN:END -->
