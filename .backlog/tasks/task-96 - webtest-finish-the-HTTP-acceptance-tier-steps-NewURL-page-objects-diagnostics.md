---
id: TASK-96
title: >-
  webtest: finish the HTTP acceptance tier (steps, NewURL, page objects,
  diagnostics)
status: Done
assignee: []
created_date: '2026-12-06T23:35:00Z'
updated_date: '2026-12-17T16:45:00Z'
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
- [x] #1 Client can target an external base URL (NewURL) with the same cookie jar/headers/assertion surface; app-bound New(t, app) unchanged.
- [x] #2 Gherkin steps exist and are tested for POST form data tables, POST/PUT/PATCH bodies, and every step package docs advertise.
- [x] #3 A documented webtest.Page page-object/component pattern exists with reusable actions, scoped find/field/submit helpers, black-box tests, and a portable page/driver seam that does not expose goquery-specific types as the required cross-tier contract.
- [x] #4 Failure output names the last request/status and includes a bounded HTML dump; no secrets or unbounded output.
- [x] #5 No new module dependencies; gofmt clean, go vet, go test -race green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend Client with NewURL, Patch/NotSee/Dump, bounded failure diagnostics, and form submission plus the portable Page/Driver/Element seam.
2. Register missing webtest/bdd form data-table and POST/PUT/PATCH body steps with exact syntax docs and diagnostics.
3. Add embedded fixtures and black-box tests for NewURL, steps, page objects/actions/components, driver seam, and failure diagnostics.
4. Update docs/wiki reference pages, testing guide, and package docs; run gates, review, and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented TASK-96 HTTP acceptance tier. Added webtest.NewURL with normalised base/path joining sharing the same cookie jar, headers, assertions, and bounded diagnostics as New; added Client.Patch, Client.NotSee, Client.Dump, and portable webtest.Driver/Element/Page seam with Visit, scoped Find, Component, Fill/Submit/SubmitForm, and HTTP form action/method/default-field resolution. Registered webtest/bdd steps for POST form data tables plus POST/PUT/PATCH JSON, text, and explicit content-type doc-string bodies; updated package docs and wiki references/guide. Added embedded page fixture, newurl/page/diagnostics black-box tests and BDD feature fixtures covering every advertised step and bounded failure diagnostics via subprocess helper. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... green, architecture tests green, golangci-lint run ./... 0 issues, just docs-site and just man-check pass. Review: round 2 found one docs guide snippet mismatch; fixed and final focused verification reported all 5 ACs PASS and no blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: webtest.NewURL; Client.Patch/NotSee/Dump/bounded failf diagnostics; transport-agnostic Driver/Element/Page with components, reusable actions, Fill/Submit/SubmitForm and form resolution; webtest/bdd POST form table and POST/PUT/PATCH JSON/text/content-type body steps; package docs, docs/wiki reference + testing guide, embedded fixtures and black-box tests; cucumber/messages promoted from indirect to direct (already present, no new module). Why: make webtest + webtest/bdd a credible PhpBrowser-style HTTP acceptance tier with a portable page seam shared by future browser/Lua tiers. Verification: gofmt clean, go build, go vet, go test -race -count=1 ./... (all packages), TestArchitecture_, golangci-lint run ./... (0 issues), just docs-site, just man-check; review all 5 ACs PASS, 0 blocking findings. Risks: redirect-following limitation and browser/Lua tiers remain out of scope (TASK-97/TASK-213); relative form action resolves like other client paths.
<!-- SECTION:FINAL_SUMMARY:END -->
