---
id: TASK-226
title: 'web/session security: cookie middleware, CSRF middleware, and security headers'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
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
Build HTTP security infrastructure per ADR-0037/doc-16 reusing hex/web and hex/session: session cookie middleware (Secure/HttpOnly/SameSite defaults, rotation/login/logout hooks, parse/size limits, context session), Laravel-hybrid CSRF middleware with the server-side session token as canonical source (meta/hidden _csrf + X-CSRF-Token; optional __Host-XSRF-TOKEN readable cookie for axios-style X-XSRF-TOKEN compatibility, always verified against the same session token; safe methods/OPTIONS exempt; login/logout protected; bearer routes exempt/configurable; canonical csrf.invalid mapped via web.ErrorMapping), security headers baseline (HSTS when HTTPS/proxy, X-Content-Type-Options, Referrer-Policy, frame/CSP configurable) and middleware ordering with existing CORS (explicit origins/credentials, preflight before auth/CSRF; no wildcard+credentials). Expose token/field helpers for views later; do not duplicate web CORS or error boundary. Add tests for cookie flags/rotation/CSRF valid/missing/wrong/rotation/login-logout/safe/bearer/optional XSRF cookie/header/size/headers/CORS ordering and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Session cookie middleware loads/saves server-side sessions with Secure/HttpOnly/SameSite/default path/name config, rotation/regenerate, logout/invalidate, size limits, and context access without importing Echo into session core.
- [ ] #2 CSRF middleware implements the Laravel hybrid with the session token as canonical: accepts hidden _csrf/X-CSRF-Token and optional __Host-XSRF-TOKEN cookie/X-XSRF-TOKEN only when equal to session token; protects login/logout mutating cookie requests, exempts safe/OPTIONS/bearer routes, rotates as needed, and returns canonical csrf.invalid mapped through web mapping with no token leakage.
- [ ] #3 Security headers baseline and middleware order integrate with existing web CORS/recover/request-id/log/error boundary; CORS stays explicit-origin/credentials-safe, never wildcard+credentials, and preflight short-circuits before auth/CSRF.
- [ ] #4 Black-box tests cover cookie flags/rotation/limits, CSRF valid/missing/wrong/cross-session/optional XSRF cookie/login/logout/bearer/safe/OPTIONS, canonical error shape, headers, CORS ordering, and architecture boundaries; focused docs/wiki updated.
- [ ] #5 No new dependencies beyond existing web/echo; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add session/http cookie middleware with secure defaults/rotation/context. 2. Add web/csrf Laravel-hybrid token/middleware/errors and config; wire security headers/middleware order with existing CORS/error boundary. 3. Add tests/fixtures and docs, run gates/review/commit.
<!-- SECTION:PLAN:END -->
