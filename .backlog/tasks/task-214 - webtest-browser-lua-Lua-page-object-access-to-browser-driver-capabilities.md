---
id: TASK-214
title: 'webtest/browser/lua: Lua page-object access to browser driver capabilities'
status: Done
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T18:16:00Z'
labels:
  - webtest
  - lua
  - browser
  - feature
milestone: m-18
dependencies:
  - TASK-97
  - TASK-213
ordinal: 214000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Expose the TASK-97 chromedp browser driver to Lua through the same portable page API from webtest/lua, plus capability-gated browser-only methods (wait_for, JS-backed interactions, dialogs/screenshot/HTML extraction where supported). The same Gherkin features, Lua steps, and Lua page objects run by selecting HTTP or browser driver; browser-only operations must be capability-gated and fail/skip clearly on HTTP. Reuse TASK-97 driver interfaces; no new driver dependency; acceptance assets remain test-owned fs.FS content (no production embedding).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex/webtest/browser/lua (or equivalent webtest/lua browser module/adapter) binds TASK-97 browser driver to the portable page API so the same features/Lua steps/Lua page objects run on HTTP or browser by driver selection.
- [x] #2 Browser-only capabilities (wait_for, JS-backed interactions, dialogs/screenshot/HTML as implemented) are explicit/capability-gated; HTTP tier reports unsupported capabilities clearly; custom page actions remain portable unless using browser-only methods.
- [x] #3 Test-owned fs.FS suite/page/action loading integrates with bdd/lua + webtest/lua (default tests/acceptance/features _test.go embed; os.DirFS alternative); generated Teal stubs/LuaDoc/catalogue/drift checks cover new methods; errors/diagnostics are useful and cleanup closes browser resources.
- [x] #4 Black-box tests cover shared page objects across HTTP/browser when Chrome is available, capability gating, JS/wait/diagnostic flows, and clean skip behavior when Chrome is absent; no new driver dependency.
- [x] #5 gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add webtest/browser/lua adapter binding TASK-97 browser.Driver/page/element to the portable require("webtest") module via a capability adapter with bounded diagnostics and explicit Close lifecycle.
2. Add minimal page:dump diagnostics to webtest/lua descriptor/docs/stub if needed, preserving HTTP unsupported-capability behavior and updating Teal tests.
3. Add black-box testdata fixtures and tests: shared page/action/feature suite over HTTP and browser, browser-only wait/js/dialog/screenshot/HTML flows, capability gating/errors, unavailable skip, cleanup, Teal stub drift, architecture boundaries.
4. Update focused docs/wiki reference, README/CONTEXT as needed; run gofmt/build/vet/race/arch/lint/lua-check/man-check/docs-site, independent review, single commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/webtest/browser/lua as a browser-tier adapter over TASK-97 browser.Driver that installs the same portable require("webtest") module/page/element API as hex/webtest/lua. NewAdapter exposes Module(), idempotent Close() (closes io.Closer drivers), Dump(), Capabilities(), Driver(); New(Bindings{Driver}) is the one-shot spelling. The adapter wraps driver queries so narrowed elements keep browser operations, gates browser-only methods on declared capabilities, and appends a bounded (2048-byte + truncation marker) dump to failed browser interactions. Added optional webtestlua.DiagnosticsDriver and page:dump() to the portable descriptor/docs/Teal stub/manpage (HTTP returns unsupported capability: browser diagnostics). Added black-box fixtures/tests: same embedded testdata/acceptance feature/Lua global steps/page/action fixture runs over HTTP (2 scenarios, @browser ignored) and real browser (4 scenarios); same portable Lua page script over both tiers; real-browser wait/click/fill/evaluate/dialog/screenshot/html/dump flows; capability gating with partial/fake drivers; custom page actions failing clearly on HTTP; bounded diagnostics; cleanup/Close idempotence; subprocess browser-unavailable skip convention honoring HEX_REQUIRE_BROWSER=1; os.DirFS loading; Teal typing/stub equality/type-error tests; architecture/no-embed/no-chromedp-production-import boundaries. Focused docs updated (reference/webtest/lua.md, reference/webtest/browser.md, reference/bdd/lua.md, guides/testing.md note, README, CONTEXT). Evidence: gofmt clean; go build ./...; go vet ./...; go test -race -count=1 ./... green; HEX_REQUIRE_BROWSER=1 go test -race -count=1 ./webtest/browser/lua ./webtest/lua green with real installed Brave browser; TestArchitecture_ green; golangci-lint run ./... 0 issues; generator drift idempotent for gen lua/gen man; just docs-site passes. Review: two rounds; round 1 blocking skip-convention CI failure fixed, round 2 all 5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/webtest/browser/lua adapter binding TASK-97 browser.Driver to the portable require("webtest") Lua page API (capability gating, wrapped element queries, bounded diagnostics, idempotent Close); added page:dump() + DiagnosticsDriver seam and regenerated Teal stub/manpage/LuaDoc; added black-box testdata fixtures/tests for shared HTTP/browser features, browser-only wait/js/dialog/screenshot/html/dump flows, gating, skip convention, cleanup, Teal drift, and architecture boundaries; updated focused docs/wiki references, README, CONTEXT. Why: gives Lua page objects explicit browser capabilities with no page/step rewrite across HTTP/browser tiers and no new driver dependency. Verification: gofmt/build/vet/full race/architecture/golangci-lint (0)/docs-site, real-browser runs with HEX_REQUIRE_BROWSER=1 via installed Brave, generator drift idempotent; review 2 rounds, 5/5 ACs PASS, 0 blocking findings. Risks: full acceptance guide/examples sweep remains TASK-215; page:dump is browser-only diagnostics; docs aliases minor duplicate.
<!-- SECTION:FINAL_SUMMARY:END -->
