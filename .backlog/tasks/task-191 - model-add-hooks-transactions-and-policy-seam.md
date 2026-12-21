---
id: TASK-191
title: 'model: add hooks, transactions, and policy seam'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-21T19:55:00Z'
labels:
  - model
  - feature
milestone: m-14
dependencies:
  - TASK-190
ordinal: 191000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the model lifecycle pipeline: validation before transaction, write-action transactions by default (reads no transaction), before/after action and persistence hooks inside the transaction, after_commit/after_rollback outside it, per-action transactional opt-out, and the policy interface seam. Side effects belong after commit; use existing hex events/queue/utility helpers only at adapter boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Write actions run in a repository/transaction abstraction by default; read actions do not; custom actions can opt out (Transactional: false); multi-step actions can use explicit repository transactions.
- [x] #2 Settled hook pipeline runs in order: validate -> begin tx -> before_create/before_update/before_destroy or before_action -> persistence -> after_create/before update/destroy or after_action -> commit -> after_commit/after_rollback.
- [x] #3 Hooks inside transactions are documented/guarded as short/local (no external I/O); after_commit/after_rollback run outside the transaction and domain events/side effects can be deferred until after commit.
- [x] #4 Policy hook interface is called at resource/action boundary with context and action metadata; no auth layer/principal implementation is invented (decision-24 remains separate).
- [x] #5 Black-box tests use fake repositories/transactions to verify hook order, rollback/after_rollback, commit/after_commit, read vs write transactions, opt-out, and policy seam; core imports only allowed kernel/utility packages.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add transaction seam (Transaction/Transactor, TransactionFromContext, RunInTransaction), hook types/WithHooks, policy interface/WithPolicy, schema wiring.
2. Implement lifecycle pipeline in dispatcher: validate -> policy -> tx begin -> before hooks -> persistence -> after hooks -> commit/rollback -> after_commit/after_rollback, with mock repo completion.
3. Add black-box tests/fixtures under model/testdata for hook order, validation-before-tx, read/write tx, commit/rollback, hook errors, opt-out, policy allow/deny, explicit/nested repo tx composition.
4. Verify gofmt/build/vet/race + targeted tests + just lint/arch; fresh reviewer; complete ACs; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented model lifecycle pipeline in model/transactions.go, model/hooks.go, model/policy.go, model/lifecycle.go with schema/definition wiring and dispatcher integration. Write actions (store/update/destroy and transactional custom actions) run through the Transaction/Transactor seam (Begin/Commit/Rollback), reads remain non-transactional, ActionSpec.Transactional(false) opts out, and RunInTransaction provides explicit/nested multi-step composition (one tx per context). Pipeline order: validation -> policy -> begin tx -> kind-specific before hook (or before_action) -> persistence -> kind-specific after hook (or after_action) -> commit -> after_commit/after_rollback; hook errors roll back and run after_rollback, commit errors roll back, after_commit failures do not roll back, and dispatch inside an active transaction is explicitly rejected so lifecycle hooks cannot fire out of order. HookCall documents short/local/no-I/O in-transaction hooks, nil Transaction outside tx, and AfterCommit as the adapter seam for events/queue; after_commit/after_rollback mask the model tx key from context. Policy seam exposes Policy/PolicyFunc/PolicyRequest with model/action/kind/context metadata and nil default allow; no principal/auth implementation added per decision-24. Docs include per-write transaction performance rationale and opt-out guidance. Black-box tests/fixture model/lifecycle_test.go + testdata/lifecycle.json cover hook order for store/update/destroy/custom/index/show, validation-before-tx, write/read tx counts and tx-seen repo calls, commit/after_commit, rollback/after_rollback, hook/commit/after_commit errors, opt-out, explicit/nested RunInTransaction, active-tx rejection, policy allow/deny/metadata/validation-skip, input/output replacement, non-transactor behavior. Evidence: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./model/... pass, go test -race ./... pass, just lint (incl. golangci-lint ./... 0 issues), go test -run '^TestArchitecture_' ./... pass. Independent review round 2: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-21T19:55:00Z

---

Groom 2026-12-21: decision-24 cited in the AC/notes is superseded by decision-30/ADR-0037; auth/principal work shipped in hex/auth + hex/session.

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added model lifecycle hooks, write-action transactions, explicit RunInTransaction escape, and the policy authorization seam. New model/transactions.go, hooks.go, policy.go, lifecycle.go; schema carries repository/hooks/policy; dispatcher validates then calls policy then lifecycle around persistence; tests/testdata/lifecycle.json verify ordering, tx semantics, rollback/commit hooks, opt-out, policy, and architecture boundaries. Verified gofmt/build/vet/race, just lint, architecture check; review 5/5 ACs, 0 blockers. Left HTTP/Lua/CLI/MCP/generator/docs for later tasks.
<!-- SECTION:FINAL_SUMMARY:END -->
