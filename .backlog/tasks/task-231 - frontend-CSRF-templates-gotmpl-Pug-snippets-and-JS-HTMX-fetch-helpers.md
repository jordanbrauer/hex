---
id: TASK-231
title: 'frontend CSRF templates: gotmpl/Pug snippets and JS/HTMX/fetch helpers'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:38:00Z'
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
ordinal: 231000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wire CSRF UX into generated frontend templates per ADR-0037/doc-16: view template funcs via view/auth provider (csrfToken, csrfField) for gotmpl and Pug/Jade; generated base layout snippets meta[name=csrf-token], hidden csrfField in forms; generated JS/TS helper (htmx configRequest + fetch/api wrapper) sending X-CSRF-Token; enable snippets when auth/web CSRF is present while existing no-auth frontends remain valid/inert; update cmd/hex init/make frontend/init --auth templates + goldens/tests; verify rendered HTML/HTMX/JS behavior against real session/csrf middleware, no token/secrets in logs, bearer API unaffected. Reuse view/markup/asset and generator systems; no framework-embedded assets.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 View provider exposes csrfToken/csrfField for gotmpl and Pug/Jade templates; generated layouts/forms include meta token + hidden field when auth/CSRF is generated and remain valid/no-op without auth.
- [ ] #2 Generated JS/TS frontend setup (htmx/fetch/API wrapper) sends X-CSRF-Token for mutating requests; bearer/API routes remain unaffected; token values are not logged or embedded in static assets.
- [ ] #3 cmd/hex init/make auth/frontend templates, goldens, and marker wiring generate the CSRF snippets without duplicating view/asset/generator engines or breaking existing scaffolds; scaffold tests cover HTML/Pug/JS output and runtime CSRF flow.
- [ ] #4 Black-box tests verify valid token passes, missing/wrong token yields canonical csrf.invalid, safe/bearer routes pass, HTMX/fetch helper sends header, cookie/session rotation works; docs updated.
- [ ] #5 No new dependencies; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add csrfToken/csrfField view funcs via provider boundary and tests. 2. Add gotmpl/Pug/JS/HTMX template snippets to generator templates/goldens auth-aware. 3. Add runtime scaffold/render tests and docs; gates/review/commit.
<!-- SECTION:PLAN:END -->
