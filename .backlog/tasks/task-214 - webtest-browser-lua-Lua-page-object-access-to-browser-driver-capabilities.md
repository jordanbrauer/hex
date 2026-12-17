---
id: TASK-214
title: 'webtest/browser/lua: Lua page-object access to browser driver capabilities'
status: To Do
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T16:20:00Z'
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
- [ ] #1 hex/webtest/browser/lua (or equivalent webtest/lua browser module/adapter) binds TASK-97 browser driver to the portable page API so the same features/Lua steps/Lua page objects run on HTTP or browser by driver selection.
- [ ] #2 Browser-only capabilities (wait_for, JS-backed interactions, dialogs/screenshot/HTML as implemented) are explicit/capability-gated; HTTP tier reports unsupported capabilities clearly; custom page actions remain portable unless using browser-only methods.
- [ ] #3 Test-owned fs.FS suite/page/action loading integrates with bdd/lua + webtest/lua (default tests/acceptance/features _test.go embed; os.DirFS alternative); generated Teal stubs/LuaDoc/catalogue/drift checks cover new methods; errors/diagnostics are useful and cleanup closes browser resources.
- [ ] #4 Black-box tests cover shared page objects across HTTP/browser when Chrome is available, capability gating, JS/wait/diagnostic flows, and clean skip behavior when Chrome is absent; no new driver dependency.
- [ ] #5 gofmt/vet/build/race/arch/lint/lua-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Expose browser driver/page/element via webtest/lua capability surface using TASK-97 interfaces. 2. Add browser-only page methods and capability detection/errors shared with TASK-213. 3. Add fixtures/tests for same page objects on both tiers, browser-only flows, skips/cleanup, stubs/docs. 4. Gates, review, commit.
<!-- SECTION:PLAN:END -->
