---
id: TASK-96
title: >-
  webtest: finish the HTTP acceptance tier (steps, NewURL, page objects,
  diagnostics)
status: To Do
assignee: []
created_date: '2026-12-06T23:35:00Z'
updated_date: '2026-12-17T16:11:00Z'
labels:
  - webtest
  - bdd
  - feature
milestone: m-18
dependencies: []
ordinal: 96000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request: make hex/webtest + hex/webtest/bdd a credible Codeception/PhpBrowser-style acceptance tier without a browser dependency, with a portable page/driver seam shared by future browser and Lua page objects. Scope: (1) webtest.NewURL(t, baseURL) for already-running servers while preserving cookies/headers/assertions; (2) missing Gherkin HTTP steps: POST form data tables, POST/PUT/PATCH bodies, advertised-but-missing steps; (3) a small transport-agnostic webtest.Page/page-component helper (Path, Root selector, Visit, scoped Find, field/submit actions) plus reusable page-action pattern/docs, avoiding goquery-specific types leaking through the portable page contract; (4) bounded failure diagnostics naming last request/status and including truncated HTML; (5) black-box tests/fixtures, package/docs updates, no new dependencies.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Client can target an external base URL (NewURL) with the same cookie jar/headers/assertion surface; app-bound New(t, app) unchanged.
- [ ] #2 Gherkin steps exist and are tested for POST form data tables, POST/PUT/PATCH bodies, and every step package docs advertise.
- [ ] #3 A documented webtest.Page page-object/component pattern exists with reusable actions, scoped find/field/submit helpers, black-box tests, and a portable page/driver seam that does not expose goquery-specific types as the required cross-tier contract.
- [ ] #4 Failure output names the last request/status and includes a bounded HTML dump; no secrets or unbounded output.
- [ ] #5 No new module dependencies; gofmt clean, go vet, go test -race green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Define transport-agnostic webtest page/driver seam and extend Client with NewURL + reusable Page helper/factories. 2. Add missing form/body Gherkin steps and bounded diagnostics. 3. Add black-box fixtures/tests for live URL, page objects/actions, steps, diagnostics; docs update. 4. Gates, review, commit.
<!-- SECTION:PLAN:END -->
