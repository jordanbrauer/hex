---
id: TASK-215
title: 'docs: Lua acceptance testing, page objects, and browser tier'
status: To Do
assignee: []
created_date: '2026-12-17T16:11:00Z'
updated_date: '2026-12-17T17:35:00Z'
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
- [ ] #1 docs/wiki has a complete guide and reference updates covering test-owned fs.FS suite layout (tests/acceptance/features default with _test.go embed, os.DirFS root alternative), no testdata requirement/no production embedding, global Given/When/Then/Step Lua/Teal steps, Lua page objects/custom methods/reusable actions, Go/Lua coexistence, HTTP vs browser drivers, capability-gated browser-only actions, and clean skip/CI expectations.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit docs for current bdd/webtest/Lua/testing references and example expectations. 2. Write guide/reference covering test-owned fs.FS layout (tests/acceptance/features + _test.go embed, os.DirFS alternative), global Given/When/Then/Step Lua/Teal step authoring (no require/tuple ceremony), page objects, actions, HTTP/browser selection and capability boundaries, and one-time Go harness/no-Go-edit scenario addition. 3. Add/update verified example snippets/fixtures and cross-links; update CONTEXT/README/stubs/man as needed. 4. Run docs-site/link/search/graph and repo gates, review, commit.
<!-- SECTION:PLAN:END -->
