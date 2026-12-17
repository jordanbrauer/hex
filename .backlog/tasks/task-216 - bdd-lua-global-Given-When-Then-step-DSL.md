---
id: TASK-216
title: 'bdd/lua: global Given/When/Then step DSL'
status: To Do
assignee: []
created_date: '2026-12-17T17:31:00Z'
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
- [ ] #1 Every bdd/lua suite environment exposes global Given, When, Then, and Step functions taking (pattern, callback, options?); step files need no require("bdd") and no return-value error checks, and all aliases register the same Gherkin expression/callback behavior.
- [ ] #2 Invalid global registrations (bad regex, missing/non-function callback, invalid/unknown options, too many captures, unbound suite) raise immediate Lua errors with script path/line; suite/loader reports them as test failures with traceback while preserving preflight validation, state, fresh env, and Go+Lua coexistence.
- [ ] #3 Teal step files using global Given/When/Then/Step type-check against ambient declarations without requiring bdd; generated stubs/docs/catalogue reflect globals, while require("bdd") remains compatible with tuple-returning module functions.
- [ ] #4 Black-box fixtures/tests cover Lua/Teal/Fennel global step files, invalid registration errors, require("bdd") compatibility, Go+Lua coexistence, preflight/state/cleanup, docs examples; decision-26 and TASK-215 wording updated.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/lua-check/man/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add suite-installed global Given/When/Then/Step Lua functions sharing registration logic with the module binding, raising clear immediate errors. 2. Add ambient Teal global type declarations/type-check prelude and update generated stubs/docs; keep require("bdd") compatibility. 3. Update fixtures/examples/tests for Lua/Teal/Fennel globals, errors, Go coexistence, preflight/state/cleanup; update decision-26/docs references and TASK-215 requirements. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
