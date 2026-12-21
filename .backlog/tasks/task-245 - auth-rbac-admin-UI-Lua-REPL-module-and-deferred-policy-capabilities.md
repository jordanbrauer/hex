---
id: TASK-245
title: 'auth/rbac: admin UI, Lua/REPL module, and deferred policy capabilities'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - auth
  - rbac
  - lua
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 245000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future RBAC capabilities from doc-16 §13: RBAC admin HTTP UI and Lua/REPL module, ABAC/tenant-scoped roles, list/query and field-level policy, role hierarchy edge policy, policy caching/distributed invalidation. Must preserve Option A typed Authorizer spine, neutral authz_rules schema, no HRN/registry, and no duplicate policy engine.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 RBAC admin HTTP UI and Lua/REPL module.
- [ ] #2 ABAC/tenant-scoped roles, list/query and field-level policy, role-hierarchy edge policy.
- [ ] #3 Policy caching and distributed invalidation preserving the Option A typed Authorizer spine, neutral authz_rules schema, and no duplicate engine.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
