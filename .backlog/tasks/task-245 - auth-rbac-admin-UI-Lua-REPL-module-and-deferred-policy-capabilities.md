---
id: TASK-245
title: 'auth/rbac: admin UI, Lua/REPL module, and deferred policy capabilities'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:33:00Z'
labels:
  - future
  - icebox
  - auth
  - rbac
  - lua
dependencies: []
ordinal: 245000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future RBAC capabilities from doc-16 §13: RBAC admin HTTP UI and Lua/REPL module, ABAC/tenant-scoped roles, list/query and field-level policy, role hierarchy edge policy, policy caching/distributed invalidation. Must preserve Option A typed Authorizer spine, neutral authz_rules schema, no HRN/registry, and no duplicate policy engine.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each capability has an explicit scoped design and tests respecting Option A/typed ownership, single role source, neutral schema, and boundary/architecture checks; admin UI/Lua surfaces use the existing RBAC Service/Provider rather than bypassing it.
<!-- AC:END -->
