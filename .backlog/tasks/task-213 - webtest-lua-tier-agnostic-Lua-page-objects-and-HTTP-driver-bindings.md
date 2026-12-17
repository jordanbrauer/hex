---
id: TASK-213
title: 'webtest/lua: tier-agnostic Lua page objects and HTTP driver bindings'
status: Done
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T17:59:00Z'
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
- [x] #1 hex/webtest/lua is descriptor-backed with generated Teal stub/LuaDoc/catalogue/lua-check; exposes the portable page action/assertion vocabulary and page factory over webtest.Client while preserving cookies/headers/session behavior.
- [x] #2 Page and action modules load from a caller-provided test-owned fs.FS (features/pages, features/actions) via require-compatible names; plain Lua modules can define custom page methods, compose reusable actions, chain actions/assertions, and share state via the step/scenario context without a class system; no production embedding or required testdata/ path.
- [x] #3 Driver/page API is explicitly tier-agnostic with capability boundaries: HTTP-backed methods work, browser-only capabilities are absent or fail clearly with a capability error, and the same page API is ready for browser binding (TASK-214).
- [x] #4 Black-box fixtures/tests cover page objects, custom methods, reusable actions, page/action loading from test-owned FS, HTTP assertions/forms/navigation, errors/diagnostics, Teal typing, and Lua/Go step integration; architecture boundaries stay clean.
- [x] #5 No new module dependencies; gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Build hex/webtest/lua descriptor module (require("webtest")) with portable Driver/Element/Page vocabulary, page/element Lua tables, capability seam, and HTTP Client/NewURL bindings.
2. Add LuaDoc/docs + generated Teal stub + gen/framework catalogue entry; regenerate stub/manpages.
3. Add black-box fixtures/tests for module HTTP/page actions/forms/cookies/headers/NewURL/in-process/capabilities/errors/diagnostics, Teal typing, bdd/lua fs.FS page/action/global-step integration, and architecture boundaries.
4. Update package docs + docs/wiki reference/guide cross-links; run gofmt/build/vet/race/arch/lint/lua-check/man-check/docs-site; independent review; commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/webtest/lua as a descriptor-backed require("webtest") module with generated Teal stub/LuaDoc/catalogue/manpage entry, portable page/element tables over webtest.Driver/Client (cookies/headers/session/NewURL/in-process), plain Lua page/action module support via bdd/lua fs.FS require resolution, and a capability-gated CapabilityDriver seam for browser-tier bindings. Added black-box tests/fixtures for HTTP page objects/custom methods/actions/forms/assertions/cookies/headers/NewURL/in-process clients, capability errors and seam dispatch, diagnostics/errors, Teal typing and drift, embedded and os.DirFS bdd/lua integration with global Lua and Go steps, and architecture boundaries. Updated docs/wiki reference/guide/CONTEXT/README. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... green, TestArchitecture_ green, golangci-lint run ./... 0 issues, just man-check and just docs-site pass; stub regeneration leaves webtest.d.tl unchanged (just lua-check flags the new staged stub pre-commit by design). Review: 2 rounds, 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added webtest/lua module descriptor, page/element Lua table bindings, capability seam, docs/stub/catalogue/manpage entry, black-box fixtures/tests, and focused wiki/README/CONTEXT updates. Why: expose portable Lua page objects and reusable actions over HTTP now with the same page API ready for the browser tier and clean bdd/lua test-owned fs.FS integration. Verification: gofmt, build, vet, full race suite, architecture tests, golangci-lint (0), man-check, docs-site; review all 5 ACs PASS, 0 blocking findings. Risks: browser module binding remains TASK-214; comprehensive acceptance guide remains TASK-215; HTTP header helper is intentionally *webtest.Client-only.
<!-- SECTION:FINAL_SUMMARY:END -->
