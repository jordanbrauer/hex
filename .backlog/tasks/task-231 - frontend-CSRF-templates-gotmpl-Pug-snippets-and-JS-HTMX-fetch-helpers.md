---
id: TASK-231
title: 'frontend CSRF templates: gotmpl/Pug snippets and JS/HTMX/fetch helpers'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - scaffolder
  - web
  - view
  - csrf
  - feature
milestone: m-20
dependencies:
  - TASK-226
  - TASK-230
references:
  - decision-30
ordinal: 231000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wire Laravel-hybrid CSRF UX into generated frontend templates per ADR-0037/doc-16: view template funcs via view/auth provider (csrfToken, csrfField) for gotmpl and Pug/Jade; generated base layout snippets meta[name=csrf-token], hidden _csrf field in forms; generated JS/TS helper (htmx configRequest + fetch/api wrapper) sending X-CSRF-Token, plus optional axios-style helper reading __Host-XSRF-TOKEN and sending X-XSRF-TOKEN; enable snippets when auth/web CSRF is present while existing no-auth frontends remain valid/inert; update cmd/hex init/make frontend/init --auth templates + goldens/tests; verify rendered HTML/HTMX/JS behavior against real session/CSRF middleware, login/logout protection, no token/secrets in logs, bearer API unaffected. Reuse view/markup/asset and generator systems; no framework-embedded assets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 View provider exposes csrfToken/csrfField for gotmpl and Pug/Jade templates; generated layouts/forms include meta token + hidden _csrf field when auth/CSRF is generated and remain valid/no-op without auth.
- [x] #2 Generated JS/TS frontend setup (htmx/fetch/API wrapper, optional axios/XSRF cookie helper) sends X-CSRF-Token or X-XSRF-TOKEN for mutating requests; bearer/API routes remain unaffected; token values are not logged or embedded in static assets.
- [x] #3 cmd/hex init/make auth/frontend templates, goldens, and marker wiring generate the hybrid CSRF snippets without duplicating view/asset/generator engines or breaking existing scaffolds; scaffold tests cover HTML/Pug/JS output and runtime CSRF flow including login/logout.
- [x] #4 Black-box tests verify valid token passes, missing/wrong token yields canonical csrf.invalid, safe/bearer routes pass, HTMX/fetch/optional cookie helper sends headers, cookie/session rotation works; docs updated.
- [x] #5 No new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add request-scoped template funcs to view and inject csrfToken/csrfField via view/provider with gotmpl/Pug/inert tests.
2. Add auth-aware CSRF layout meta, hidden form field, auth login/logout form snippets, and JS/TS HTMX/fetch/XSRF helpers to frontend/auth generators and goldens.
3. Add black-box render/scaffold/runtime tests for CSRF flow, helpers, and login/logout protection.
4. Update focused auth/CSRF/view/scaffold docs and regenerate manpages; run gates, review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented request-scoped view template funcs (WithRequestFuncs/Bundle.RequestFuncs) with view/provider injecting csrfToken/csrfField for gotmpl and Pug/Jade; helpers are session-bound, HTML-escaped, and inert without session middleware. Generated frontend layouts now carry the csrf meta tag, home templates carry a hex:auth-forms marker where make auth / make frontend inject login/logout forms with hidden _csrf fields, and JS/TS csrf helpers (HTMX configRequest, csrfFetch/apiFetch, X-CSRF-Token, optional __Host-XSRF-TOKEN -> X-XSRF-TOKEN) are emitted and lint-clean. Generated session-auth providers mount session + CSRF middleware globally and rotate/clear tokens through session hooks. Added black-box provider/render/scaffold/generated-app runtime tests plus a Node runtime check for JS helpers. Updated focused auth/session/CSRF/view/CLI/scaffold docs and regenerated docs/man/hex.1.md. Gates: gofmt clean, go build, go vet, go test -race, golangci-lint 0 issues, gen lua no drift, gen man stable, just examples, just docs-site, just example-site; reviewer round 2 verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added request-scoped view funcs and view/provider csrfToken/csrfField injection; added CSRF meta/forms/JS/TS helper templates and auth-form marker wiring for init --auth, make auth, and make frontend; made generated session auth mount CSRF globally; added provider/scaffold/generated-app/Node runtime tests and focused docs/manpage updates. Why: deliver hybrid CSRF template and JS/HTMX/fetch UX for generated apps per ADR-0037/doc-16 while keeping no-auth scaffolds inert and safe. Verification: gofmt clean, go build ./..., go vet ./..., go test -race ./..., golangci-lint run (0 issues), go run ./cmd/hex gen lua (no stub drift), go run ./cmd/hex gen man (stable), just examples, just docs-site, just example-site; independent review 5/5 ACs PASS with 0 blocking findings. Risks/follow-ups: full auth/security audit sweep remains TASK-232; generated session middleware ordering is session -> CSRF -> route auth guard (fail-closed, noted for audit).
<!-- SECTION:FINAL_SUMMARY:END -->
