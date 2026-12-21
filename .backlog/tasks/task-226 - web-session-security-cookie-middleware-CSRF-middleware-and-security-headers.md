---
id: TASK-226
title: 'web/session security: cookie middleware, CSRF middleware, and security headers'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - web
  - session
  - csrf
  - security
  - infra
milestone: m-20
dependencies:
  - TASK-225
references:
  - decision-30
ordinal: 226000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build HTTP security infrastructure per ADR-0037/doc-16 reusing hex/web and hex/session: session cookie middleware (Secure/HttpOnly/SameSite defaults, rotation/login/logout hooks, parse/size limits, context session), Laravel-hybrid CSRF middleware with the server-side session token as canonical source (meta/hidden _csrf + X-CSRF-Token; optional __Host-XSRF-TOKEN readable cookie for axios-style X-XSRF-TOKEN compatibility, always verified against the same session token; safe methods/OPTIONS exempt; login/logout protected; bearer routes exempt/configurable; canonical csrf.invalid mapped via web.ErrorMapping), security headers baseline (HSTS when HTTPS/proxy, X-Content-Type-Options, Referrer-Policy, frame/CSP configurable) and middleware ordering with existing CORS (explicit origins/credentials, preflight before auth/CSRF; no wildcard+credentials). Expose token/field helpers for views later; do not duplicate web CORS or error boundary. Add tests for cookie flags/rotation/CSRF valid/missing/wrong/rotation/login-logout/safe/bearer/optional XSRF cookie/header/size/headers/CORS ordering and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Session cookie middleware loads/saves server-side sessions with Secure/HttpOnly/SameSite/default path/name config, rotation/regenerate, logout/invalidate, size limits, and context access without importing Echo into session core.
- [x] #2 CSRF middleware implements the Laravel hybrid with the session token as canonical: accepts hidden _csrf/X-CSRF-Token and optional __Host-XSRF-TOKEN cookie/X-XSRF-TOKEN only when equal to session token; protects login/logout mutating cookie requests, exempts safe/OPTIONS/bearer routes, rotates as needed, and returns canonical csrf.invalid mapped through web mapping with no token leakage.
- [x] #3 Security headers baseline and middleware order integrate with existing web CORS/recover/request-id/log/error boundary; CORS stays explicit-origin/credentials-safe, never wildcard+credentials, and preflight short-circuits before auth/CSRF.
- [x] #4 Black-box tests cover cookie flags/rotation/limits, CSRF valid/missing/wrong/cross-session/optional XSRF cookie/login/logout/bearer/safe/OPTIONS, canonical error shape, headers, CORS ordering, and architecture boundaries; focused docs/wiki updated.
- [x] #5 No new dependencies beyond existing web/echo; gofmt/vet/build/race/arch/lint/man-check/docs-site checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add hex/session/http Echo cookie middleware with secure cookie config, load/save/regenerate/destroy/logout helpers, request-scoped hooks, limits, and context access.
2. Add hex/web/csrf Laravel-hybrid CSRF middleware, token/field/rotate/clear helpers, canonical csrf.invalid and web ErrorMapping helper, bearer/safe/OPTIONS exemptions, optional __Host-XSRF-TOKEN cookie.
3. Add web security headers baseline/config, validate CORS deny wildcard+credentials, and align middleware order (recover -> request id/log -> security headers -> CORS -> compression -> consumer stack).
4. Add black-box tests and testdata for session/http, web/csrf, web headers/CORS/order, web/provider config/CORS validation, and architecture boundaries.
5. Update focused docs/wiki references/guides, README, package docs; run gofmt/build/vet/race/arch/lint/man/lua/docs-site; independent review; commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented hex/session/http Echo cookie middleware (secure cookie config from session.CookieConfig, lazy GetOrCreate, Regenerate with old-ID invalidation and hooks, Save/Destroy/Logout, request-context access, header/value/count limits incl. split Cookie headers, duplicate rejection, persist on handler error while preserving handler error), hex/web/csrf Laravel-hybrid middleware/token/field/rotate/clear helpers (canonical session token, _csrf form incl. multipart/DELETE, X-CSRF-Token, optional __Host-XSRF-TOKEN/X-XSRF-TOKEN, constant-time compare, cookie-only rejected, safe/OPTIONS exempt, bearer exempt only with no active session by default or explicit IsBearer classifier, auto-rotate on session regenerate, clear on logout, canonical csrf.invalid 403 with csrf.ErrorMapping(419) support, no token leakage), and web security baseline/config (X-Content-Type-Options, Referrer-Policy, X-Frame-Options, configurable CSP/HSTS/TrustProxy, DisableSecurityHeaders, server.security_headers.* provider config) with CORS wildcard+credentials/wildcard+explicit validation and middleware order recover -> request ID/logger -> security headers -> CORS -> compression, preserving panic logging/compression cleanup. Added black-box tests, architecture boundary tests, provider config fixture, and focused docs/wiki/README updates. No new dependencies.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/session/http cookie middleware, hex/web/csrf Laravel-hybrid CSRF middleware/helpers, web security headers/CORS validation/middleware-order integration, provider config for security headers, black-box/architecture tests, and focused docs/wiki references/guides. Why: TASK-226 web/session security foundation per ADR-0037/doc-16. Verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race -count=1 ./..., go test -run '^TestArchitecture_' ./..., golangci-lint run ./... (0 issues), just lua-check, just man-check, just docs-site all pass. Risks/notes: auth/authz middleware (TASK-227/228/229), generators (TASK-230/231), and docs/security audit sweep (TASK-232) remain out of scope; default bearer CSRF exemption requires no active session, explicit IsBearer configures dedicated bearer-only routes.
<!-- SECTION:FINAL_SUMMARY:END -->
