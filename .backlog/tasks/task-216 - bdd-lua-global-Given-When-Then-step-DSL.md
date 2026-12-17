---
id: TASK-216
title: 'bdd/lua: global Given/When/Then step DSL'
status: Done
assignee: []
created_date: '2026-12-17T17:31:00Z'
updated_date: '2026-12-17T17:40:00Z'
labels:
  - bdd
  - lua
  - feature
milestone: m-18
dependencies:
  - TASK-212
ordinal: 216000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Replace the primary Lua/Teal step-authoring UX with global Given(pattern, fn, options?), When(...), Then(...), and Step(...) installed by the suite loader, so step files need no require("bdd") and no (true, err) checks. Keep require("bdd") as an advanced/programmatic descriptor module for compatibility. Invalid global registrations raise immediate Lua errors with script path/line; suite/loader fails with traceback. Add ambient Teal global declarations so step files type-check without require("bdd"), update generated stubs/docs/examples/tests.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Every bdd/lua suite environment exposes global Given, When, Then, and Step functions taking (pattern, callback, options?); step files need no require("bdd") and no return-value error checks, and all aliases register the same Gherkin expression/callback behavior.
- [x] #2 Invalid global registrations (bad regex, missing/non-function callback, invalid/unknown options, too many captures, unbound suite) raise immediate Lua errors with script path/line; suite/loader reports them as test failures with traceback while preserving preflight validation, state, fresh env, and Go+Lua coexistence.
- [x] #3 Teal step files using global Given/When/Then/Step type-check against ambient declarations without requiring bdd; generated stubs/docs/catalogue reflect globals, while require("bdd") remains compatible with tuple-returning module functions.
- [x] #4 Black-box fixtures/tests cover Lua/Teal/Fennel global step files, invalid registration errors, require("bdd") compatibility, Go+Lua coexistence, preflight/state/cleanup, docs examples; decision-26 and TASK-215 wording updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/man/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add suite-installed global Given/When/Then/Step Lua functions sharing registration logic with the module binding, raising clear immediate errors. 2. Add ambient Teal global type declarations/type-check prelude and update generated stubs/docs; keep require("bdd") compatibility. 3. Update fixtures/examples/tests for Lua/Teal/Fennel globals, errors, Go coexistence, preflight/state/cleanup; update decision-26/docs references and TASK-215 requirements. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented suite-installed global Given/When/Then/Step functions in bdd/lua, sharing a single registerL parsing/validation path with the require("bdd") module; globals raise immediate Lua errors via RaiseError carrying script path/line and return no values. Added Bindings.InstallGlobals (called by newSuite for every fresh suite env), exported GlobalTypeStub rendered from the same New descriptor (ambient Given/When/Then/Step + global step_options record), and per-file fresh Teal env prelude compilation in compileTeal so Teal step files type-check without require("bdd"). Updated bdd.d.tl/module/docs/wiki/CONTEXT/manpage to use globals as primary API while keeping require("bdd") tuple functions; updated decision-26/TASK-215 global wording. Converted acceptance/Lua/Teal/Fennel fixtures to globals; added globals fixture and globalerrors fixtures (bad regex, missing/non-function callback, unknown/mistyped options, too many captures) plus unbound-global and subprocess traceback tests, ambient Teal sample/type-error tests; existing registration fixture retains require("bdd") tuple compatibility. Verification: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./...; architecture tests; golangci-lint 0 issues; generator idempotence (gen lua/gen man no further changes); just docs-site pass. Note: just lua-check/man-check flag intended modified generated files against HEAD until commit; verified via generator reruns and descriptor/stub tests. Reviewer verdict: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: bdd/lua now installs global Given/When/Then/Step DSL per suite environment with immediate path/line Lua errors, ambient Teal global declarations/step_options record, regenerated docs/stub/manpage/wiki/CONTEXT, converted Lua/Teal/Fennel fixtures plus new global and error fixtures/tests; kept require("bdd") tuple module compatibility. Why: replaces tuple/require ceremony for step authors while preserving preflight, state reset, fresh envs, Go+Lua coexistence, and descriptor/stub gates. Verification: gofmt/build/vet/race/arch/lint/docs-site and generator idempotence; reviewer 5/5 ACs PASS, 0 blockers. Risks: Teal compilation prelude is local to bdd/lua and duplicates part of teal.Compile internals; Teal step files still declare their own global state type.
<!-- SECTION:FINAL_SUMMARY:END -->
