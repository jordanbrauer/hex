---
id: TASK-232
title: >-
  docs and security audit: auth/security guide, threat model, and boundary
  verification
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:39:00Z'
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
ordinal: 232000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Complete documentation and security audit for auth/security foundation per ADR-0037/doc-16: docs/wiki guides/reference covering auth default user/password setup, generated User model safety, UserProvider/PasswordProvider, session/cookie defaults and stores, CSRF gotmpl/Pug/JS snippets, CORS/security headers/middleware order, Basic/htpasswd file providers (fs.FS/path/bytes/string sources; no memory provider), typed abilities/Check/Can/Route guards, default deny/401-403-404, roles claims and optional future RBAC/Casbin, crypt keyring/key generate/rotation, canonical errors/log/telemetry/audit, threat model/checklist, deferred items (RBAC, JWT/OAuth, password reset/2FA, crypt Lua). Update CONTEXT/README/reference/TOC/search links; verify worked snippets/end-to-end tests (HTTP session/CSRF/CORS/basic/file/crypt/authz/model/scaffold) including upgrade/migration notes; audit reuse/boundaries and no secrets/login leaks. Run full gates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki provides complete auth/security guide/reference with verified examples covering generated user/password + custom providers, sessions/cookies/stores, CSRF templates/JS, CORS/headers/order, Basic/htpasswd file providers, typed abilities/Check/Can/routes, roles claims/RBAC deferral, crypt/key rotation, canonical errors/observability, and threat checklist.
- [ ] #2 End-to-end security tests and verified temp-module/scaffold flows prove login/logout/session rotation/CSRF reject/missing/valid/CORS/basic/file/crypto rotation/authz allow-deny-404-403-401 across model/HTTP/Lua/MCP boundaries; no secrets/password hashes/stack in logs or errors.
- [ ] #3 Reuse/boundary audit confirms no duplication of hash/id/validate/ratelimit/db/config/web/errors/model/generator engine; core auth/session/crypt packages remain transport/model/provider-free; docs/man/lua stubs/CLI references updated.
- [ ] #4 CONTEXT/README/reference/TOC/search/graph links updated; docs-site/example-site/docs search/graph checks; generated app and examples gates pass.
- [ ] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site/example-site/examples checks pass; no new unjustified dependencies.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit all implemented auth/security packages/docs/tests against ADR-0037/doc-16 and security checklist; fix gaps. 2. Write guide/reference/threat model and update CONTEXT/README/TOC/search links with verified examples. 3. Run end-to-end security/scaffold/example checks and full gates; review/commit.
<!-- SECTION:PLAN:END -->
