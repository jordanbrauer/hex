---
id: TASK-213
title: 'webtest/lua: tier-agnostic Lua page objects and HTTP driver bindings'
status: To Do
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T16:20:00Z'
labels:
  - webtest
  - lua
  - feature
milestone: m-18
dependencies:
  - TASK-96
  - TASK-212
ordinal: 213000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build hex/webtest/lua: a descriptor-backed Lua module exposing the portable webtest page/driver vocabulary from TASK-96 (visit/fill/submit/find/see/not_see/status/current_path/assertions) plus page factories/loaders for test-owned features/pages and shared features/actions modules. Pages are plain Lua tables/modules with reusable custom methods/actions (Codeception-style); HTTP driver maps to webtest.Client; API is tier-agnostic so the browser driver can plug in later, with unsupported browser-only operations failing clearly. Default consumer layout uses tests/acceptance/features embedded only in _test.go (no production embedding; no required testdata/), with top-level os.DirFS supported; framework loaders never embed assets. Include generated Teal stub, LuaDoc, catalogue/lua-check entry, and docs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/webtest/lua is descriptor-backed with generated Teal stub/LuaDoc/catalogue/lua-check; exposes the portable page action/assertion vocabulary and page factory over webtest.Client while preserving cookies/headers/session behavior.
- [ ] #2 Page and action modules load from a caller-provided test-owned fs.FS (features/pages, features/actions) via require-compatible names; plain Lua modules can define custom page methods, compose reusable actions, chain actions/assertions, and share state via the step/scenario context without a class system; no production embedding or required testdata/ path.
- [ ] #3 Driver/page API is explicitly tier-agnostic with capability boundaries: HTTP-backed methods work, browser-only capabilities are absent or fail clearly with a capability error, and the same page API is ready for browser binding (TASK-214).
- [ ] #4 Black-box fixtures/tests cover page objects, custom methods, reusable actions, page/action loading from test-owned FS, HTTP assertions/forms/navigation, errors/diagnostics, Teal typing, and Lua/Go step integration; architecture boundaries stay clean.
- [ ] #5 No new module dependencies; gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define portable webtest Lua module/descriptors and page-object factory/loader API over TASK-96 page/driver seam. 2. Implement HTTP driver bindings and test-owned fs.FS page/action require loading integrated with bdd/lua suite context (tests/acceptance/features default, os.DirFS alternative); no production asset embedding. 3. Add LuaDoc/stub/catalogue and docs/fixtures; ensure capability model ready for browser adapter. 4. Add black-box tests and gates, review, commit.
<!-- SECTION:PLAN:END -->
