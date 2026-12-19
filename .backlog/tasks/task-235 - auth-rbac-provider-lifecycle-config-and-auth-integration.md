---
id: TASK-235
title: 'auth/rbac/provider: lifecycle, config, and auth integration'
status: To Do
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-19T03:00:00Z'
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
ordinal: 235000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/auth/rbac/provider per ADR-0037/doc-16 §6.2: provider lifecycle/config wiring for optional managed RBAC: embedded auth/rbac config defaults + env/config overrides, Register no I/O/container.Make, Boot resolves DB/config via hex/db+hex/config and constructs policy.Enforcer with hex/policy/sql neutral adapter, loads policy and binds rbac service/enricher/optional enforcer, integrates role enrichment with auth provider/UserProvider/Principal and session/basic/file guards, Reload reloads policy/SQL rules without duplicate enforcers, Shutdown releases resources; canonical errors/safe reporting; no Casbin dependency in auth core, no duplicate policy SQL adapter/enforcer/provider. Add black-box provider/config/lifecycle/reload/role-change integration tests (session/basic/file/custom provider), config precedence/invalid config, failure cleanup, architecture boundaries, focused docs. Do NOT implement generator/scaffold (TASK-236).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/auth/rbac/provider embeds config defaults (rbac.toml/cue) with env/config precedence and validates settings; Register binds lazily with no I/O/Make; Boot resolves DB + SQL adapter/enforcer/service/enricher; Shutdown/Reload clean up/reload without duplicate enforcers or shared auth side effects.
- [ ] #2 RBAC provider integrates with auth provider/UserProvider/Principal enrichment and session/basic/file guards so enabled RBAC role claims/permissions work in existing auth flows; no Casbin in auth core and no duplicate policy store/adapter/provider.
- [ ] #3 Role/permission changes persist through authz_rules and are visible after reload/reload-sensitive operations; provider failure cleanup/partial-boot safety and canonical errors verified; config/env override/disable/custom-provider behavior documented/tested.
- [ ] #4 Black-box tests cover lifecycle/order/no-Make, config precedence/invalid config, SQLite DB adapter/enforcer, reload/role-change visibility, session/basic/file/custom provider integration, concurrency/race, architecture boundaries; focused docs updated.
- [ ] #5 No new dependencies beyond existing policy/Casbin/db/config/provider; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define provider/config/enricher lifecycle and binding names over hex/auth+rpc/sql. 2. Implement Boot/Reload/Shutdown, DB/config resolution, enforcer/service/enricher wiring and auth-guard integration. 3. Add provider/config/reload integration tests/docs and run gates/review/commit.
<!-- SECTION:PLAN:END -->
