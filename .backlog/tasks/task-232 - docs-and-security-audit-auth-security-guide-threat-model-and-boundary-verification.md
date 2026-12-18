---
id: TASK-232
title: >-
  docs and security audit: auth/security guide, threat model, and boundary
  verification
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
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
Complete documentation and security audit for auth/security foundation per ADR-0037/doc-16: docs/wiki guides/reference covering auth default login/logout/me + app CLI user create flows (no self-registration/change-password UI in m-20), generated User model safety, UserProvider/PasswordProvider, session/cookie defaults and stores, Laravel-hybrid CSRF (meta/hidden _csrf + X-CSRF-Token + optional __Host-XSRF-TOKEN/X-XSRF-TOKEN) gotmpl/Pug/JS/HTMX snippets, CORS/security headers/middleware order, Basic/htpasswd file providers (Argon2id+bcrypt; fs.FS/path/bytes/string sources; no memory provider), split CollectionAbilities/ResourceAbilities with resource-loading controllers/auth.Can and 404-before-403, default deny/401-403-404, optional --roles simple claim/roles claims and optional future RBAC/Casbin, default login throttle via hex/ratelimit, crypt keyring/key generate/rotation (generated app command), canonical errors/log/telemetry/audit, threat model/checklist, deferred items. Update CONTEXT/README/reference/TOC/search links; verify worked snippets/end-to-end tests (HTTP session/CSRF/CORS/basic/file/crypt/authz/model/scaffold/user create) including upgrade/migration notes; audit reuse/boundaries and no secrets/login leaks. Run full gates.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki provides complete auth/security guide/reference with verified examples covering generated user/password + custom providers, login/logout/me + user create CLI, sessions/cookies/stores, hybrid CSRF templates/JS, CORS/headers/order, Basic/htpasswd Argon2id+bcrypt providers, split collection/resource abilities/Check/Can/resource-loading routes, optional roles flag/RBAC deferral, crypt/key rotation/app key command, throttle, canonical errors/observability, and threat checklist.
- [ ] #2 End-to-end security tests and verified temp-module/scaffold flows prove login/logout/user create/session rotation/CSRF hybrid reject/missing/valid/cookie-header/CORS/basic/file/crypto rotation/authz collection-resource allow-deny-404-403-401/login throttle across model/HTTP/Lua/MCP boundaries; no secrets/password hashes/stack in logs or errors.
- [ ] #3 Reuse/boundary audit confirms no duplication of hash/id/validate/ratelimit/db/config/web/errors/model/generator engine; core auth/session/crypt packages remain transport/model/provider-free; docs/man/lua stubs/CLI references updated.
- [ ] #4 CONTEXT/README/reference/TOC/search/graph links updated; docs-site/example-site/docs search/graph checks; generated app and examples gates pass.
- [ ] #5 gofmt/vet/build/race/arch/lint/lua-check/man-check/docs-site/example-site/examples checks pass; no new unjustified dependencies.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit all implemented auth/security packages/docs/tests against ADR-0037/doc-16 and security checklist; fix gaps. 2. Write guide/reference/threat model and update CONTEXT/README/TOC/search links with verified examples. 3. Run end-to-end security/scaffold/example checks and full gates; review/commit.
<!-- SECTION:PLAN:END -->
