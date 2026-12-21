---
id: TASK-236
title: 'scaffold: --rbac managed auth scaffold and remove --roles simple claims'
status: Done
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - scaffolder
  - auth
  - policy
  - security
  - feature
milestone: m-21
dependencies:
  - TASK-233
  - TASK-234
  - TASK-235
references:
  - decision-30
ordinal: 236000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update auth scaffolding for RBAC per ADR-0037/doc-16 §6.2: remove the superseded --roles simple claim flag/column/templates/tests from init --auth/make auth/generated User; add optional --rbac flag (init --auth --rbac, make auth --rbac; standalone generator semantics per existing make commands) that generates managed RBAC: neutral authz_rules migration via policy/sql, app/provider/rbac.go + config/auth.toml [auth.rbac] wiring through auth/rbac/provider, generated Authorizer examples using rbac helpers/Option A, generated app CLI commands for role/permission management (e.g. rbac assign/remove/grant/revoke/list; safe/clear output), and integration with session/basic/file guards. Generated User has no roles column; no user_roles/casbin_rule tables; no duplicate migrations/providers/key/session wiring; preserve markers/preflight/idempotence and existing no-RBAC auth scaffold. Add generated app compile/boot/runtime tests for login/logout/me + RBAC allow/deny/401/403/404, CLI role/permission commands persistence/reload, no --roles flag/column, custom provider path, no Casbin in default no-RBAC scaffold; update CLI help/manpages/scaffold docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 --roles simple claim flag/column/templates/tests are removed from auth scaffolds; default auth remains role-free (no roles schema/user_roles), and optional --rbac is the managed RBAC flag/path.
- [x] #2 init --auth --rbac and make auth --rbac reuse generator service/blueprints/markers to generate neutral authz_rules migration, config/auth.toml [auth.rbac], app/provider/rbac.go wiring auth/rbac/provider, generated Authorizer examples using typed RBAC helpers, and app rbac management CLI commands.
- [x] #3 Generated RBAC app compiles/boots and authenticates via session/basic/file guards with role/permission checks/allow/deny/401/403/404; role/permission CLI changes persist through authz_rules and reload/reload state without duplicate providers/migrations/schema; no casbin_rule/user_roles/user.roles is generated.
- [x] #4 No-RBAC scaffold remains unchanged/safe (no roles flag/column or authz_rules migration); custom auth provider remains replaceable; markers/preflight/idempotence tested; CLI help/manpages/focused scaffold docs updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site/example-site/examples checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Remove --roles simple claim templates/tests/flags and add --rbac generation blueprint/templates over neutral authz_rules + rbac provider. 2. Generate RBAC app CLI management commands and secure wiring/markers/preflight. 3. Add scaffold/generated-app RBAC/no-RBAC/custom-provider tests and update docs/manpages; gates/review/commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented --rbac managed auth scaffold and removed --roles simple claims. Added auth-rbac blueprint/templates (app/provider/rbac.go wiring auth/rbac/provider with Namespace auth.rbac; app/command/rbac/root.go assign/remove/grant/revoke/list CLI), neutral authz_rules migration via policy/sql, config/auth.toml [rbac] auth.rbac settings + rbacprovider.Configs wiring, Option A Authorizer helpers (rbac.Named/Collection/Authorize/Require) with Go ownership checks, provider.RBAC() ordered before Auth, command/model/config marker wiring, and preflight/idempotence/dry-run support. Removed --roles flags/templates/user column/docs references; default auth and no-RBAC scaffolds stay role-free (no roles/user_roles/authz_rules/casbin artifacts). Added scaffold tests for RBAC files/markers/preflight/dry-run/forced rerun/upgrade/no-database/removed flag/no-RBAC safety and generated-app runtime tests for session/basic/file guards covering neutral schema, Authorizer allow/deny/401/403/404, CLI persistence across reboot/reload, no duplicate providers/migrations/schema. Updated CLI help/long/example, generated manpages, scaffold README/AGENTS, and focused wiki docs. Verification: gofmt clean, go build ./..., go vet ./..., golangci-lint run ./... 0 issues, go test -race -count=1 ./... green, TestArchitecture_* green, just lua-check, just docs-site, just example-site, just examples green; man-check verified via regen snapshot (docs/man/hex.1.md updated and matches generated output). Independent reviewer verdict 5/5 ACs PASS, 0 blocking findings; applied non-blocking missingBootProviders duplicate RBAC guard.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added --rbac managed auth scaffold (authz_rules migration, rbac provider wiring/config, Option A Authorizer helpers, rbac CLI), removed --roles simple claim path and its templates/docs, and added scaffold/generated-app RBAC/no-RBAC/custom-provider tests plus help/manpage/wiki updates. Why: implement TASK-236 per ADR-0037/doc-16 §6.2 with RBAC as the single managed role source and default auth role-free. Verification: gofmt/build/vet/golangci-lint/race/arch/lua-check/docs-site/example-site/examples green; independent review 5/5 PASS. Risks: TASK-237 docs/security audit remains; non-blocking residual dead roles []string param in generated default auth repository/command left to preserve no-RBAC template signature, and pre-existing deploy-observe-secure RBAC note is TASK-237 scope.
<!-- SECTION:FINAL_SUMMARY:END -->
