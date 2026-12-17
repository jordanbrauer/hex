---
id: TASK-215
title: 'docs: Lua acceptance testing, page objects, and browser tier'
status: To Do
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T16:11:00Z'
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
Document the complete acceptance-testing story: embedded fs.FS features/suites, Lua/Teal Gherkin steps, plain Lua page objects and reusable actions, custom page methods, HTTP vs browser driver selection, capability-gated browser-only actions, plus the Go webtest.Page/NewURL path. Add a worked example layout/feature/steps/pages/actions + test runner and update docs/wiki reference for bdd, webtest, webtest/bdd, Lua bindings/testing guide, CONTEXT/README as needed; keep Teal stubs/manpages/CLI docs accurate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki has a complete guide and reference updates covering embedded fs.FS suite layout, Lua/Teal steps, Lua page objects/custom methods/reusable actions, Go/Lua coexistence, HTTP vs browser drivers, capability-gated browser-only actions, and clean skip/CI expectations.
- [ ] #2 A worked example (feature + steps + pages + actions + runner) is verified to compile/run against the implemented APIs; pages and steps demonstrate reusable Codeception-style actions and both HTTP/browser driver selection where applicable.
- [ ] #3 CONTEXT/README/reference pages and Teal/Lua docs are consistent; no stale claims that Lua steps/page objects are unimplemented or that page objects are Go-only; CLI/manpage surfaces updated only if changed.
- [ ] #4 docs-site/search/graph/link checks and relevant Go/Lua/man/example gates pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit docs for current bdd/webtest/Lua/testing references and example expectations. 2. Write guide/reference covering step authoring, page objects, actions, suite tree, HTTP/browser selection and capability boundaries. 3. Add/update verified example snippets/fixtures and cross-links; update CONTEXT/README/stubs/man as needed. 4. Run docs-site/link/search/graph and repo gates, review, commit.
<!-- SECTION:PLAN:END -->
