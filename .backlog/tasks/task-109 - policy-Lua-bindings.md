---
id: TASK-109
title: 'policy: Lua bindings'
status: Done
assignee: []
created_date: '2026-12-07T01:14:00Z'
updated_date: '2026-12-07T22:00:00Z'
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
- [x] #1 hex/policy/lua exposes New(bindings) *lua.Module with documented functions and a generated stub.
- [x] #2 Provider installs the module in Register and no-ops cleanly without a shared lua environment.
- [x] #3 Black-box Lua tests cover each function and the error path; Teal type-check test passes.
- [x] #4 wrapped-libraries/AGENTS/docs updated only if the surface changes them.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add policy/lua module descriptor (New + enforce/roles_for_user/has_role), embedded module.md/docs, generated policy.d.tl, genlua catalog entry.
2. Install the descriptor from policy/provider Register after building the enforcer, soft-resolving the shared lua environment (no-op without it).
3. Black-box Lua tests against policy/testdata RBAC (allow/deny, arity/model error, roles, has_role true/false, optional domain) + Teal stub check; provider install/no-op tests.
4. Update docs (ADR-0026 citation, read-only boundary), regen stub + manpage.
5. Verify gofmt/build/vet/race, just examples, just lua-check, gen-man idempotent, just lint.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design at pickup (2026-12-07): v1 is read-only. Functions: enforce(...) (variadic model request args via TASK-128; returns (boolean, err)), roles_for_user(user, domain?) -> ({string}, err), has_role(user, role, domain?) -> (boolean, err). No add_policy/remove_policy/add_role_for_user in Lua; policy mutation stays Go-side and is documented as such. Do not invent a permit alias; enforce is the verb. Provider installs the descriptor in Register after building/binding the enforcer, soft no-op without a shared lua env. Model/adapter still come from the existing provider fields; add a policy/lua catalog entry and generated stub; tests use the existing policy/testdata RBAC model.

Implemented (2026-12-07): policy/lua exposes New(Bindings) *lua.Module with enforce/roles_for_user/has_role in the ADR-0026 descriptor shape. The surface is read-only — no mutation verbs (add_policy/remove_policy/add_role_for_user stay Go-side on *policy.Enforcer) and no permit alias. enforce is variadic (hexlua.Variadic(), consumed via Call.ArgValues) so the Casbin model's request definition owns arity and types; every function returns the (value, err) tuple, so a denial is (false, nil) and a failed call is (nil, message). Optional trailing domain maps to domain-scoped GetRolesForUser/HasRoleForUser; empty or nil domain takes the unscoped path, which on a domain-scoped model answers empty/false rather than erroring (documented in module.md and the per-function docs). policy/provider installs the descriptor in Register after building the enforcer and soft no-ops when no shared "lua" environment is bound, matching cache/queue. Added the genlua catalog entry, generated policy/lua/policy.d.tl, regenerated docs/man/hex.3.md, and updated the wiki lua-bindings/repl pages with the read-only boundary. Tests: black-box Lua tests over the repo's policy/testdata RBAC fixtures (allow/deny, denial-vs-error, wrong arity, non-string args, roles, has_role, domainless empty/nil domain) plus an embedded domain-scoped model (scoped and unscoped questions), Teal valid/typecheck/mistyped-sample tests, a genlua stub-drift test, and provider install/no-op tests. Review: round 1 approve (4/4 ACs, 0 blocking), round 2 approve on the nit-fix delta (0 blocking); nits fixed: policy stub-drift test, //go:embed for package fixtures, unscoped-domain docs, precise domainless-test name.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new hex/policy/lua binding package (descriptor, module.md, docs/*.md, generated policy.d.tl, black-box Lua + Teal stub tests, testdata domain model/policy); policy/provider Register install with a soft no-op when no shared lua env is bound; genlua catalog entry; regenerated docs/man/hex.3.md; wiki lua-bindings/repl docs describing the read-only boundary. Why: closes the policy gap in the Lua API parity milestone using the settled descriptor shape rather than a new binding style.

Verification: gofmt -l clean; go build ./...; go vet ./...; go test -race -count=1 ./... green; just lua-check and just man-check clean (generated stub and manpage match the descriptor, no drift); just examples green; GOTOOLCHAIN=go1.26.11 just lint -> 0 issues (golangci-lint v2.15.0). Two independent review rounds: round 1 approve (4/4 ACs, 0 blocking), round 2 approve on the nit-fix delta (0 blocking).

Risks: the Lua surface is additive; enforce arity is model-defined, so a wrong argument count arrives as (nil, message). The enforcer-error branches in roles_for_user/has_role are defensive and effectively unreachable with Casbin's default role manager, so they carry no direct test.
<!-- SECTION:FINAL_SUMMARY:END -->
