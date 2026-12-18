---
id: TASK-226
title: 'web/session security: cookie middleware, CSRF middleware, and security headers'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:38:00Z'
labels:
  - web
  - session
  - csrf
  - security
  - infra
milestone: m-20
dependencies:
  - TASK-225
ordinal: 226000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build HTTP security infrastructure per ADR-0037/doc-16 reusing hex/web and hex/session: session cookie middleware (Secure/HttpOnly/SameSite defaults, rotation/login/logout hooks, parse/size limits, context session), CSRF middleware (session-bound random synchronizer token, safe methods exempt, header/form token verification, canonical csrf.invalid error mapped via web.ErrorMapping, bearer routes exempt/configurable), security headers baseline (HSTS when HTTPS/proxy, X-Content-Type-Options, Referrer-Policy, frame/CSP configurable) and middleware ordering with existing CORS (explicit origins/credentials, preflight before auth/CSRF; no wildcard+credentials). Expose token/field helpers for views later; do not duplicate web CORS or error boundary. Add tests for cookie flags/rotation/CSRF valid/missing/wrong/rotation/safe/bearer/size/headers/CORS ordering and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Session cookie middleware loads/saves server-side sessions with Secure/HttpOnly/SameSite/default path/name config, rotation/regenerate, logout/invalidate, size limits, and context access without importing Echo into session core.
- [ ] #2 CSRF middleware generates/session-binds random tokens, verifies header/form tokens on cookie-auth mutating methods, exempts safe/OPTIONS/bearer routes, rotates as needed, and returns canonical csrf.invalid errors mapped through web mapping with no token leakage.
- [ ] #3 Security headers baseline and middleware order integrate with existing web CORS/recover/request-id/log/error boundary; CORS stays explicit-origin/credentials-safe and preflight short-circuits before auth/CSRF.
- [ ] #4 Black-box tests cover cookie flags/rotation/limits, CSRF valid/missing/wrong/cross-session/bearer/safe/OPTIONS, canonical error shape, headers, CORS ordering, and architecture boundaries; focused docs/wiki updated.
- [ ] #5 No new dependencies beyond existing web/echo; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add session/http cookie middleware with secure defaults/rotation/context. 2. Add web/csrf token/middleware/errors and config; wire security headers/middleware order with existing CORS/error boundary. 3. Add tests/fixtures and docs, run gates/review/commit.
<!-- SECTION:PLAN:END -->
