---
id: TASK-96
title: >-
  webtest: finish the HTTP acceptance tier (steps, NewURL, page objects,
  diagnostics)
status: To Do
assignee: []
created_date: '2026-12-06T23:35:00Z'
labels:
  - webtest
  - bdd
  - feature
milestone: m-1
dependencies: []
ordinal: 96000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-06): make hex/webtest + hex/webtest/bdd a credible Codeception/PhpBrowser-style acceptance tier without a browser dependency. Today: Client wraps an in-process app (httptest around the Echo server), Gherkin steps cover navigation/status/text/element assertions, but several gaps remain.

Scope:
1. webtest.NewURL(t, baseURL) (or equivalent) to point the same Client/assertion API at an already-running server — the real hex site serve binary, a staging URL, binary smoke tests — while keeping cookies/headers/assertions identical. webtest.New(t, app) stays.
2. webtest/bdd missing steps: POST form with a Gherkin data table, POST/PUT/PATCH body (json/text), and any other step the package doc advertises but does not register. gobdd supports msgs.DataTable as a step parameter, so no new dependency is needed.
3. A page-object/page-component pattern: a small webtest.Page helper (Path, Root selector, Visit, scoped Find, fields/submit helpers) plus a docs page showing page objects and reusable components, Codeception-style.
4. Failure diagnostics: assertions and step failures report the last request, status, and a truncated HTML dump (or an explicit Dump helper) so failures are debuggable.
5. Black-box tests: embedded .feature fixtures under testdata for the new steps, NewURL tested against an httptest server, page helper tests; docs updated (package doc stops promising only future work).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Client can target an external base URL (NewURL) with the same cookie jar/headers/assertion surface; New app-bound mode unchanged.
- [ ] #2 Gherkin steps exist and are tested for POST form (data table), POST/PUT/PATCH body, and every step the package doc advertises.
- [ ] #3 A documented webtest.Page page-object/component pattern exists (helper + docs page) with black-box tests.
- [ ] #4 Failure output names the last request/status and includes a bounded HTML dump; no secrets or unbounded output.
- [ ] #5 No new module dependencies; gofmt clean, go vet, go test -race green.
<!-- AC:END -->
