---
id: TASK-233
title: 'policy/sql: neutral authz_rules store and SQL adapter'
status: Done
assignee: []
created_date: '2026-12-19T03:00:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - policy
  - db
  - security
  - infra
milestone: m-21
dependencies: []
references:
  - decision-30
ordinal: 233000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/policy/sql infrastructure per ADR-0037/doc-16 §6.2: generic neutral authz_rules table/migrations (SQLite+Postgres) with columns kind (grant|role), subject, object, action, effect and uniqueness, no casbin_* table/column names; implement policy.Adapter (LoadPolicy/SavePolicy/AddPolicy/RemovePolicy/RemoveFilteredPolicy) over hex/db mapping grants↔Casbin p and role assignments↔Casbin g internally; transactional/concurrent safety, validation/errors via canonical hex/errors, query/listing helpers if useful, reload support. Reuse existing hex/policy wrapper and hex/db/raw SQL migration conventions; no new policy engine/wrapper/deps. Add black-box SQLite/Postgres-dialect migration/adapter tests, corrupt/invalid rows, concurrency/race, architecture boundaries, docs/package docs. Do NOT implement auth/rbac service/provider or generators (TASK-234+).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/policy/sql stores policy rules in a neutral authz_rules table (kind grant|role, subject, object, action, effect, unique constraint); no casbin_rule/ptype/v0..v5 schema leaks into migrations.
- [x] #2 SQL adapter implements policy.Adapter over hex/db mapping grant↔p and role↔g internally with transaction-safe Load/Save/Add/Remove/RemoveFiltered, validation/error taxonomy, and reload; SQLite and Postgres dialect/migration SQL covered.
- [x] #3 Black-box tests cover migration up/down/idempotence, round-trip grants/roles/wildcards/effects, malformed rows, duplicate/unique behavior, filtered removes, concurrent reads/writes/race, SQLite runtime integration and Postgres dialect paths; architecture boundaries and package docs updated.
- [x] #4 Reuses existing hex/policy and hex/db; no new module dependencies; no auth/rbac/provider/generator code in this ticket.
- [x] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add neutral authz_rules SQLite/Postgres up/down migrations + package docs/sentinels.
2. Implement policy.Adapter (Load/Save/Add/Remove/RemoveFiltered), List helper, dialect binding, reload via Enforcer.LoadPolicy.
3. Add black-box tests: migration SQL/up-down/idempotence, SQLite runtime enforcer round-trip grants/roles/wildcards/effects, corrupt/invalid rows, duplicates, filtered removes, concurrency/race, Postgres dialect SQL, architecture boundary; docs reference update.
4. Run gates + independent review + commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/policy/sql: neutral authz_rules schema + SQLite/Postgres up/down migrations with kind grant|role CHECK + unique constraint, no Casbin schema names; Store implements policy.Adapter (p<->grant, g<->role) over *sql.DB with dialect binding, transactional SavePolicy, List/filtered removes, canonical hex/errors sentinels (ErrInvalidConfig/ErrInvalidRule/ErrUnsupportedPolicy/ErrCorrupt/ErrExists/ErrStore), corrupt-row validation, and reload via Enforcer.LoadPolicy. Added black-box SQLite runtime + capture-driver Postgres placeholder tests for migrations, grants/roles/wildcards/effects, SavePolicy replacement, malformed rows, duplicates, filtered removes, concurrency under -race, architecture boundary; updated policy reference docs and CONTEXT adapter line. No new deps, no auth/rbac/provider/generator scope.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/policy/sql package, neutral authz_rules migrations for SQLite/Postgres, adapter/list/reload implementation, tests/fixtures, architecture boundary test, docs. Why: m-21 neutral RBAC storage foundation per ADR-0037/doc-16 §6.2 before auth/rbac service/provider/scaffold tasks. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., architecture tests, golangci-lint run ./... (0 issues), just man-check, just lua-check. Risks: Postgres path verified SQL/placeholder capture rather than live Postgres server; tenant/domain g extensions remain explicitly unsupported (deferred).
<!-- SECTION:FINAL_SUMMARY:END -->
