---
id: TASK-235
title: 'auth/rbac/provider: lifecycle, config, and auth integration'
status: Done
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - auth
  - policy
  - provider
  - security
  - feature
milestone: m-21
dependencies:
  - TASK-233
  - TASK-234
references:
  - decision-30
ordinal: 235000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/auth/rbac/provider per ADR-0037/doc-16 §6.2: provider lifecycle/config wiring for optional managed RBAC: embedded auth/rbac config defaults + env/config overrides, Register no I/O/container.Make, Boot resolves DB/config via hex/db+hex/config and constructs policy.Enforcer with hex/policy/sql neutral adapter, loads policy and binds rbac service/enricher/optional enforcer, integrates role enrichment with auth provider/UserProvider/Principal and session/basic/file guards, Reload reloads policy/SQL rules without duplicate enforcers, Shutdown releases resources; canonical errors/safe reporting; no Casbin dependency in auth core, no duplicate policy SQL adapter/enforcer/provider. Add black-box provider/config/lifecycle/reload/role-change integration tests (session/basic/file/custom provider), config precedence/invalid config, failure cleanup, architecture boundaries, focused docs. Do NOT implement generator/scaffold (TASK-236).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/auth/rbac/provider embeds config defaults (rbac.toml/cue) with env/config precedence and validates settings; Register binds lazily with no I/O/Make; Boot resolves DB + SQL adapter/enforcer/service/enricher; Shutdown/Reload clean up/reload without duplicate enforcers or shared auth side effects.
- [x] #2 RBAC provider integrates with auth provider/UserProvider/Principal enrichment and session/basic/file guards so enabled RBAC role claims/permissions work in existing auth flows; no Casbin in auth core and no duplicate policy store/adapter/provider.
- [x] #3 Role/permission changes persist through authz_rules and are visible after reload/reload-sensitive operations; provider failure cleanup/partial-boot safety and canonical errors verified; config/env override/disable/custom-provider behavior documented/tested.
- [x] #4 Black-box tests cover lifecycle/order/no-Make, config precedence/invalid config, SQLite DB adapter/enforcer, reload/role-change visibility, session/basic/file/custom provider integration, concurrency/race, architecture boundaries; focused docs updated.
- [x] #5 No new dependencies beyond existing policy/Casbin/db/config/provider; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define hex/auth/rbac/provider embedded rbac.toml/cue config, explicit env/config precedence/validation, lifecycle bindings, and canonical errors over hex/db + hex/config + hex/policy/sql.
2. Implement Boot/Reload/Shutdown: resolve DB/dialect/config, construct neutral SQL adapter/enforcer/service/enricher, reuse enforcer on unchanged config reload with LoadPolicy, transactional swap/cleanup, disable path, optional enforcer/service/enricher bindings.
3. Integrate RBAC role enrichment and request-context service into hex/auth/provider provider wrapping and Services guards so session/basic/file/custom providers get enriched Principal.Roles and rbac helpers; keep auth core transport/Casbin-free.
4. Add black-box provider tests/fixtures: config precedence/invalid, lazy Register/no-Make, lifecycle/order, SQLite adapter/enforcer, reload/role-change pointers+persistence/failure cleanup, session/basic/file/custom auth integration, concurrency/race, architecture boundaries; update reference auth/policy/README docs.
5. Run gates (gofmt/build/vet/race targeted+full/man-check/lua-check/arch, lint noted), independent review, mark ACs Done, one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/auth/rbac/provider per ADR-0037/doc-16 §6.2: embedded rbac.toml/rbac.cue defaults (enabled=true, dialect derives from database.driver; HEX_RBAC_ENABLED/HEX_RBAC_DIALECT overrides), canonical ErrInvalidConfig/ErrNotInitialized/ErrDisabled errors, lazy Register-only bindings (rbac, rbac.config, rbac.service, rbac.enricher, rbac.enforcer), and Boot/Reload/Shutdown over hex/config + bound hex/db *sql.DB + neutral hex/policy/sql authz_rules adapter + rbac Enforcer/Service/Enricher. Reload calls LoadPolicy on the existing enforcer when DB/dialect are unchanged (preserving Enricher/Service identities consumed by auth guards), otherwise builds transactionally and preserves previous state on failure; Shutdown clears state/cached bindings without closing the shared DB; disabled skips DB/enforcer resolution and leaves custom role claims untouched. Integrated enrichment into hex/auth/provider via PrincipalEnricher/EnricherBinding (default rbac.enricher) wrapping UserProvider/PasswordProvider results for custom/session/basic/file guards, plus rbac.Enricher.Context installing the RBAC Service in request context through Services.Require/Optional/Attempt/Login. Black-box provider_test coverage includes config precedence/env/disable/invalid CUE, lazy Register/no-Make, SQLite adapter/enforcer neutral rows, reload pointer-preservation and external/role-change visibility, corrupt-reload preservation, missing-table partial-boot cleanup, concurrent checks+reload under race, session/basic/file/custom provider integration, architecture import boundary; docs updated in reference/auth.md, reference/policy.md, guides/authentication.md, README, doc-1. No generator/scaffold work (TASK-236/237) and no new dependencies.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/auth/rbac/provider with embedded rbac.toml/rbac.cue config, lifecycle bindings, SQLite/Postgres neutral policy/sql enforcer wiring, in-place rule reload, transactional shutdown/disable semantics, and auth guard enrichment/context integration via hex/auth/provider; added black-box lifecycle/config/reload/integration/concurrency/architecture tests and focused docs. Why: complete managed RBAC provider slice of m-21 per ADR-0037/doc-16 §6.2 without duplicating policy storage/engine or touching auth core. Verification: gofmt -l . clean; go build ./...; go vet ./...; golangci-lint run ./... 0 issues; targeted go test -race -count=1 ./auth/... ./policy/...; full go test -race -count=1 ./... (second run green after known TASK-240 TestDocsCommand_serveDevTurnsWatchingOn watcher flake on first run); just arch; just man-check; just lua-check; just docs-site. Risks: when RBAC Reload changes dialect/DB binding and rebuilds the Enricher, hex/auth/provider must reload too to pick up the replacement; unchanged DB/dialect reloads preserve wiring. Generator/scaffold intentionally left to TASK-236/237.
<!-- SECTION:FINAL_SUMMARY:END -->
