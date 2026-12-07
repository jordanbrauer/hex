---
id: TASK-109
title: 'policy: Lua bindings'
status: To Do
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T21:35:00Z'
labels:
  - lua
  - feature
milestone: m-8
dependencies:
  - TASK-103
ordinal: 109000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone "Lua API parity": add Lua bindings for hex/policy in the decision-18 module-descriptor shape (Authorization — enforce/permit/roles, with clear error tuples.). Follow the (value, err) tuple convention and ship a generated Teal stub; register from the package's provider in Register (soft no-op when no shared lua env). Do not add a new binding implementation style — extend the descriptor/builder if something is missing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/policy/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [ ] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [ ] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [ ] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design at pickup (2026-12-07): v1 is read-only. Functions: enforce(...) (variadic model request args via TASK-128; returns (boolean, err)), roles_for_user(user, domain?) -> ({string}, err), has_role(user, role, domain?) -> (boolean, err). No add_policy/remove_policy/add_role_for_user in Lua; policy mutation stays Go-side and is documented as such. Do not invent a permit alias; enforce is the verb. Provider installs the descriptor in Register after building/binding the enforcer, soft no-op without a shared lua env. Model/adapter still come from the existing provider fields; add a policy/lua catalog entry and generated stub; tests use the existing policy/testdata RBAC model.
<!-- SECTION:NOTES:END -->
