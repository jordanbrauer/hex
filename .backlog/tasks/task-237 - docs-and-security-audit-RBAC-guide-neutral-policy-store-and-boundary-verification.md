---
id: TASK-237
title: >-
  docs and security audit: RBAC guide, neutral policy store, and boundary
  verification
status: Done
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - docs
  - security
  - audit
  - rbac
milestone: m-21
dependencies:
  - TASK-236
references:
  - decision-30
ordinal: 237000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete docs and security audit for optional managed RBAC per ADR-0037/doc-16 §6/13: docs/wiki guide/reference covering --rbac scaffold (init --auth --rbac/make auth --rbac), neutral authz_rules store/migrations (no casbin_* schema), Casbin under hex/policy + policy/sql adapter, RBAC service API/role enrichment/Option A typed Authorizer with ownership in Go, role/permission naming/wildcards/effects, app rbac management CLI, session/basic/file guard integration/reload, no user.roles/user_roles or simple --roles path, custom provider/claims path, default deny/401-403-404, canonical errors/audit/logs/telemetry, threat model updates, upgrade/migration from custom claims to RBAC, and explicit deferred work from doc-16 §13 (role hierarchy/ABAC/tenant/list-field/cache/admin UI/Lua module, JWT/API-key/OAuth/JWKS, auth flows, browser auth tests, crypt extras, actor/queue/MCP/security events/event bus). Update CONTEXT/README/reference/threat model/TOC/search links/manpages/Lua stubs as needed; verify end-to-end generated RBAC app, policy SQL migrations, session/basic/file, CLI role operations, reload, model/HTTP/Lua/MCP/CLI authz conformance, no secret/policy leaks; audit reuse/boundaries (policy/sql, auth/rbac, auth core transport-free/no Casbin, no duplicate wrapper) and run full gates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki has complete RBAC guide/reference covering --rbac scaffold, neutral authz_rules schema/SQL adapter/Casbin boundary, service API/enrichment/Option A typed abilities/ownership, role permission naming/wildcards/effects, CLI management, session/basic/file integration/reload, no simple --roles/user.roles/user_roles, custom provider/claims path, 401/403/404/canonical errors/audit/logs, migration/upgrade notes, threat model, and explicit deferred work list.
- [x] #2 End-to-end generated RBAC app/temp-module tests verify init --auth --rbac/make auth --rbac, neutral SQL migration/persistence, login/logout/me with role/permission allow/deny/401/403/404, CLI assign/grant/revoke/list, reload/visibility, basic/file/session guards, no --roles/user.roles/user_roles/casbin_rule schema, custom provider path, and no secret/policy leak across HTTP/Lua/MCP/CLI/model.
- [x] #3 Reuse/boundary audit confirms policy/sql+hex/policy adapter reuses hex/db/policy, auth/rbac core avoids transport/model/provider/generator imports and no Casbin in auth core, no duplicate policy store/enforcer/wrapper/provider; architecture tests cover new packages.
- [x] #4 CONTEXT/README/reference/TOC/search/graph links/threat model updated; docs-site/example-site/generated-app/examples checks pass; CLI manpages/Lua stubs regenerated only if needed.
- [x] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site/example-site/examples checks pass; no new unjustified dependencies.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit RBAC implementation, policy/sql, auth/rbac, providers, scaffold and tests against ADR-0037/doc-16 §6/13, threat model, and architecture boundaries; identify and fix real gaps with regression tests.
2. Complete docs/wiki RBAC guide and reference (--rbac scaffold, neutral authz_rules store, Casbin/policy boundary, service API, wildcards/effects, typed ownership, CLI, guards/reload, errors/audit, custom claims upgrade, threat model, deferred §13 list) and update CONTEXT/README/TOC/search/graph links; regenerate manpages/Teal stubs only if needed.
3. Extend/verify end-to-end generated RBAC app and boundary tests across init/make scaffold, SQL migrations, login/me, allow/deny/401/403/404, CLI assign/grant/revoke/list, reload, basic/file/session guards, custom provider, and no secret/policy leaks on HTTP/Lua/MCP/CLI/model; run full gates, independent review, then one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Completed RBAC docs/security audit and regressions for m-21 final slice. Added docs/wiki RBAC guide (Manage roles with RBAC) and reference (RBAC management) covering --rbac scaffold, neutral authz_rules schema/policy/sql adapter/Casbin boundary, service API/enrichment/Option A typed ownership, naming/wildcards/effects/hierarchy, app rbac CLI, session/basic/file guards+reload, no --roles/user.roles/user_roles/casbin_rule, custom provider/claims and upgrade path, 401/403/404/canonical errors/audit/logs/telemetry, threat model, and explicit doc-16 §13 deferred list. Updated CONTEXT/README/ADR-0011/ADR-0037/doc-1, authentication/install/deploy/init/make/policy/threat-model and TOC/search/graph via new pages. Security/code audit fixed stale generated auth roles remnants (UserAuthRepository.Create signature and user create command) with regression assertions, and added RBAC denial projection conformance across HTTP/Lua/MCP/CLI/dispatcher/model surfaces asserting safe action attrs and no role/subject/effect/policy-row leaks; extended generated RBAC HTTP /me and 403 leak checks. Boundary audit confirmed policy/sql+policy over hex/db/policy, auth/rbac transport/model/provider/generator-free and Casbin-free auth core, no duplicate store/enforcer/wrapper/provider, architecture tests cover new packages. Evidence: generated-app init/make auth variants (session/basic/file, RBAC and no-RBAC), policy/sql migrations, rbac/provider lifecycle, model authz conformance, docs-site/example-site/examples, full gates; independent reviewer 5/5 ACs PASS, 0 blocking findings (2 rounds).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added complete RBAC guide/reference + cross-links/threat-model/deferred work, corrected stale RBAC docs/ADRs/README/CONTEXT, removed dead roles remnants from generated auth repository/command with regression checks, and added RBAC denial leak conformance across HTTP/Lua/MCP/CLI/dispatcher/model. Why: finish TASK-237 docs/security audit for ADR-0037/doc-16 §6/13 and verify managed RBAC boundaries/end-to-end safety. Verification: gofmt clean, go build ./..., go vet ./..., golangci-lint run ./... 0 issues, full go test -race -count=1 ./... green, architecture tests green, just lua-check/man-check/docs-site/example-site/examples green; no new dependencies. Review: independent subagent verdict 5/5 ACs PASS, 0 blocking findings. Risks: deferred doc-16 §13 items remain explicitly out of scope; generated-app custom provider path covered by auth/rbac/provider tests plus generated custom-provider auth test.
<!-- SECTION:FINAL_SUMMARY:END -->
