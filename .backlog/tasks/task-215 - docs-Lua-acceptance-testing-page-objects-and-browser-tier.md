---
id: TASK-215
title: 'docs: Lua acceptance testing, page objects, and browser tier'
status: Done
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T18:34:00Z'
labels:
  - docs
  - bdd
  - webtest
  - lua
milestone: m-18
dependencies:
  - TASK-212
  - TASK-213
  - TASK-214
ordinal: 215000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Document the complete acceptance-testing story: test-owned fs.FS features/suites (default tests/acceptance/features with //go:embed in _test.go; top-level features/ via os.DirFS alternative; no testdata/ requirement and no production-binary embedding), global Given/When/Then/Step Lua/Teal step authoring (no require/tuple ceremony), plain Lua page objects and reusable actions, custom page methods, HTTP vs browser driver selection, capability-gated browser-only actions, plus the Go webtest.Page/NewURL path. Add a worked example layout/feature/steps/pages/actions + one-time Go runner harness showing adding scenarios requires only Gherkin/Lua edits, and update docs/wiki reference for bdd, webtest, webtest/bdd, Lua bindings/testing guide, CONTEXT/README as needed; keep Teal stubs/manpages/CLI docs accurate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki has a complete guide and reference updates covering test-owned fs.FS suite layout (tests/acceptance/features default with _test.go embed, os.DirFS root alternative), no testdata requirement/no production embedding, global Given/When/Then/Step Lua/Teal steps, Lua page objects/custom methods/reusable actions, Go/Lua coexistence, HTTP vs browser drivers, capability-gated browser-only actions, and clean skip/CI expectations.
- [x] #2 A worked example (feature + steps + pages + actions + one-time Go runner harness) is verified to compile/run against the implemented APIs; adding scenarios/files requires no Go edits, and pages/steps demonstrate reusable Codeception-style actions and both HTTP/browser driver selection where applicable.
- [x] #3 CONTEXT/README/reference pages and Teal/Lua docs are consistent; no stale claims that Lua steps/page objects are unimplemented or that page objects are Go-only; CLI/manpage surfaces updated only if changed.
- [x] #4 docs-site/search/graph/link checks and relevant Go/Lua/man/example gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit implemented bdd/lua, webtest, webtest/lua, browser/lua APIs and existing references/guides.
2. Build and run a temp-module worked acceptance example (tests/acceptance harness, features/steps/pages/actions, Teal/Fennel, HTTP and browser tiers) to verify every snippet.
3. Write docs/wiki/content/guides/acceptance-testing.md and update reference docs (bdd, bdd/lua, webtest, webtest/bdd, webtest/lua, webtest/browser, testing guide, README/CONTEXT as needed).
4. Run docs-site/docs-site graph/search/link checks, lua-check, man-check, architecture tests, lint, vet, race tests; independent review; commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/acceptance-testing.md covering test-owned fs.FS layout (tests/acceptance/features + _test.go //go:embed; top-level features/ via os.DirFS), one-time Go harness with HTTP (webtest.New + webtest/lua) and browser (chromedp + browser/lua adapter with ErrBrowserUnavailable skip and HEX_REQUIRE_BROWSER=1), worked features/steps/pages/actions, Teal ambient/type-check plus .d.tl sibling, Fennel, per-scenario state, preflight error examples, no testdata requirement/no production embedding, and the no-Go-edit extension loop. Updated bdd, bdd/lua, webtest, webtest/bdd, webtest/lua, webtest/browser, testing guide, README, and CONTEXT; fixed browser skip snippets and Submit/SubmitForm path wording; cross-linked the new guide. Verified snippets in /tmp/hex-acceptance-example (HTTP, os.DirFS, Fennel/Teal, Go step, real Brave browser), /tmp/hex-acceptance-snippets (WithSetup + .d.tl page), and preflight transcripts in /tmp/hex-acceptance-preflight. No production embed or API/generator changes. Round-2 independent reviewer: no blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added the acceptance-testing guide and updated reference, testing-guide, README, and CONTEXT docs with cross-links and corrected boundary/skip/API claims. Why: document the completed Lua/Teal/Fennel acceptance stack, page objects, and HTTP/browser tiers end to end. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... (all packages; Brave installed and real-browser + docs/wiki smoke tests ran), architecture tests, golangci-lint run ./... (0 issues), just lua-check, just man-check, just docs-site, just example-site, docs search/graph/index checks, plus temp worked-example runs. Risks: docs-only change; no API or behavior changes.
<!-- SECTION:FINAL_SUMMARY:END -->
