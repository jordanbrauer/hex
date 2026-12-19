---
id: TASK-233
title: 'policy/sql: neutral authz_rules store and SQL adapter'
status: To Do
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-19T03:00:00Z'
labels:
  - policy
  - db
  - security
  - infra
milestone: m-21
dependencies: []
ordinal: 233000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/policy/sql infrastructure per ADR-0037/doc-16 §6.2: generic neutral authz_rules table/migrations (SQLite+Postgres) with columns kind (grant|role), subject, object, action, effect and uniqueness, no casbin_* table/column names; implement policy.Adapter (LoadPolicy/SavePolicy/AddPolicy/RemovePolicy/RemoveFilteredPolicy) over hex/db mapping grants↔Casbin p and role assignments↔Casbin g internally; transactional/concurrent safety, validation/errors via canonical hex/errors, query/listing helpers if useful, reload support. Reuse existing hex/policy wrapper and hex/db/raw SQL migration conventions; no new policy engine/wrapper/deps. Add black-box SQLite/Postgres-dialect migration/adapter tests, corrupt/invalid rows, concurrency/race, architecture boundaries, docs/package docs. Do NOT implement auth/rbac service/provider or generators (TASK-234+).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/policy/sql stores policy rules in a neutral authz_rules table (kind grant|role, subject, object, action, effect, unique constraint); no casbin_rule/ptype/v0..v5 schema leaks into migrations.
- [ ] #2 SQL adapter implements policy.Adapter over hex/db mapping grant↔p and role↔g internally with transaction-safe Load/Save/Add/Remove/RemoveFiltered, validation/error taxonomy, and reload; SQLite and Postgres dialect/migration SQL covered.
- [ ] #3 Black-box tests cover migration up/down/idempotence, round-trip grants/roles/wildcards/effects, malformed rows, duplicate/unique behavior, filtered removes, concurrent reads/writes/race, SQLite runtime integration and Postgres dialect paths; architecture boundaries and package docs updated.
- [ ] #4 Reuses existing hex/policy and hex/db; no new module dependencies; no auth/rbac/provider/generator code in this ticket.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define neutral authz_rules schema/migrations and Casbin adapter mapping helpers. 2. Implement policy.Adapter queries/transactions/reload and canonical errors. 3. Add SQLite/Postgres-dialect/concurrency/corrupt tests and docs; gates/review/commit.
<!-- SECTION:PLAN:END -->
