---
id: TASK-232
title: >-
  docs and security audit: auth/security guide, threat model, and boundary
  verification
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - docs
  - security
  - audit
milestone: m-20
dependencies:
  - TASK-224
  - TASK-225
  - TASK-226
  - TASK-227
  - TASK-228
  - TASK-229
  - TASK-230
  - TASK-231
references:
  - decision-30
ordinal: 232000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete documentation and security audit for auth/security foundation per ADR-0037/doc-16: docs/wiki guides/reference covering auth default login/logout/me + app CLI user create flows (no self-registration/change-password UI in m-20), generated User model safety, UserProvider/PasswordProvider, session/cookie defaults and stores, Laravel-hybrid CSRF (meta/hidden _csrf + X-CSRF-Token + optional __Host-XSRF-TOKEN/X-XSRF-TOKEN) gotmpl/Pug/JS/HTMX snippets, CORS/security headers/middleware order, Basic/htpasswd file providers (Argon2id+bcrypt; fs.FS/path/bytes/string sources; no memory provider), split CollectionAbilities/ResourceAbilities with resource-loading controllers/auth.Can and 404-before-403, default deny/401-403-404, optional --roles simple claim/roles claims and optional future RBAC/Casbin, default login throttle via hex/ratelimit, crypt keyring/key generate/rotation (generated app command), canonical errors/log/telemetry/audit, threat model/checklist, deferred items. Update CONTEXT/README/reference/TOC/search links; verify worked snippets/end-to-end tests (HTTP session/CSRF/CORS/basic/file/crypt/authz/model/scaffold/user create) including upgrade/migration notes; audit reuse/boundaries and no secrets/login leaks. Run full gates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki provides complete auth/security guide/reference with verified examples covering generated user/password + custom providers, login/logout/me + user create CLI, sessions/cookies/stores, hybrid CSRF templates/JS, CORS/headers/order, Basic/htpasswd Argon2id+bcrypt providers, split collection/resource abilities/Check/Can/resource-loading routes, optional roles flag/RBAC deferral, crypt/key rotation/app key command, throttle, canonical errors/observability, and threat checklist.
- [x] #2 End-to-end security tests and verified temp-module/scaffold flows prove login/logout/user create/session rotation/CSRF hybrid reject/missing/valid/cookie-header/CORS/basic/file/crypto rotation/authz collection-resource allow-deny-404-403-401/login throttle across model/HTTP/Lua/MCP boundaries; no secrets/password hashes/stack in logs or errors.
- [x] #3 Reuse/boundary audit confirms no duplication of hash/id/validate/ratelimit/db/config/web/errors/model/generator engine; core auth/session/crypt packages remain transport/model/provider-free; docs/man/lua stubs/CLI references updated.
- [x] #4 CONTEXT/README/reference/TOC/search/graph links updated; docs-site/example-site/docs search/graph checks; generated app and examples gates pass.
- [x] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site/example-site/examples checks pass; no new unjustified dependencies.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit all implemented auth/security packages/docs/tests against ADR-0037/doc-16 and security checklist; fix gaps with regression tests.
2. Write auth/security guide, reference pages, threat model/security checklist, and update CONTEXT/README/TOC/search/graph links with verified examples.
3. Run end-to-end security/scaffold/example verification and full gates; review and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Audit findings fixed with focused regressions:
- auth guards (auth/http, auth/basic) now attach log principal correlation for one canonical boundary error report; auth/http architecture allowlist updated.
- web/csrf expires stale __Host-XSRF-TOKEN cookies before the handler responds when no session backs them (also covers stale sessions cleared by the auth guard).
- generated session-auth scaffold now wires global middleware in documented order: session -> optional auth guard -> CSRF -> route guards; template comments/generated README updated.
- generated auth e2e tests added for generic credential errors/default throttle 429/no leak reporting and identity-before-CSRF principal correlation.
- new architecture tests guard session/file and session/sql boundaries.
Documentation: added operations/threat-model.md (assets, trust boundaries, threats/controls, checklist, residual/deferred) and updated auth/session/csrf/crypt/web/errors/log/model/CLI docs, README, CONTEXT, AGENTS, SECURITY, wrapped-libraries, and regenerated docs/man.
Residual/deferred accurately documented: optional RBAC/Casbin, JWT/API-key/OAuth, registration/password reset/2FA, crypt Lua/CLI encrypt, actor/queue propagation, automatic security.denied audit events, per-process login throttle, model projections deferring resource ownership checks unless restricted.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: audited all auth/security packages against ADR-0037/doc-16 and the security checklist, fixed guard principal correlation, stale XSRF cleanup, generated middleware ordering, and added focused regressions + session/file/session/sql architecture tests; wrote the threat model and updated the auth/session/csrf/crypt/error/CLI reference set and repo docs/manpages.
Why: complete the m-20 auth/security foundation with accurate, verified documentation and boundary/security enforcement.
Verification: gofmt -s -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./... (all packages pass); architecture tests pass; golangci-lint run ./... 0 issues; just lua-check; just man-check; just docs-site (search+graph include threat model); just example-site; just examples; manual temp scaffold verified init --auth --frontend ts, user create, key generate --write .env, login/logout/me, CSRF missing 403, token rotation, 401 after logout, no secret/hash/key leaks, generated go test ./... pass.
Risks: no deferred features added; residual limits (trusted Lua no sandbox, TLS/trusted proxy assumptions, per-process login throttle, projection resource-ownership caveat, Basic credentials repeated, XSRF Secure in local HTTP) documented in the threat model.
Review: subagent verdict 5/5 ACs pass, 0 blocking findings (round 1); optional doc notes fixed.
<!-- SECTION:FINAL_SUMMARY:END -->
