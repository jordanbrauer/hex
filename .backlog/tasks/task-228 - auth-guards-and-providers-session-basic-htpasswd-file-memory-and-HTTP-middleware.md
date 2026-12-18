---
id: TASK-228
title: 'auth guards and providers: session, basic, htpasswd file, and HTTP middleware'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
labels:
  - auth
  - session
  - security
  - feature
milestone: m-20
dependencies:
  - TASK-225
  - TASK-226
  - TASK-227
ordinal: 228000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build auth transport adapters per ADR-0037/doc-16: session guard using hex/session + web/session middleware; basic auth guard (HTTP Basic, TLS warning, no session/CSRF, 401+WWW-Authenticate); htpasswd-compatible hex/auth/file UserProvider+PasswordProvider parsing user:hash lines (Argon2id PHC via hex/hash and bcrypt via existing golang.org/x/crypto/bcrypt; generated files use Argon2id; comments/blank lines; accepts fs.FS/path and bytes/string/reader sources so tests/demos need no memory provider; secure perms); default login throttle via hex/ratelimit (per-IP + identifier, configurable limits, canonical rate_limited/generic unauthorized, no auth-core dependency); provider wiring/config (guards, providers, login/logout/attempt, middleware). Auth HTTP middleware sets Principal/User in context, supports Require/Optional and canonical 401; Attempt/Login/Logout use session guard/token rotation; no CSRF/session duplication outside owned packages. Add provider lifecycle and tests for session/basic/file auth, login/logout/throttle, header/cookie handling, no enumeration, malformed htpasswd/hash, provider config, architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Session guard authenticates via session cookie/user provider, rotates session on login, invalidates on logout, sets Principal+typed User in context; auth.Attempt/Login/Logout and middleware Require/Optional work with canonical errors and no user enumeration.
- [ ] #2 Basic guard verifies HTTP Basic via PasswordProvider, returns 401+WWW-Authenticate, requires no session/CSRF, warns on plain HTTP/TLS config; htpasswd file provider parses standard user:hash lines from fs.FS/path or bytes/string/reader, verifies Argon2id PHC via hex/hash and bcrypt via existing x/crypto/bcrypt, handles comments/blanks/perms, and needs no separate memory provider.
- [ ] #3 Login attempts are throttled by default through hex/ratelimit keyed per-IP + identifier (configurable, canonical rate_limited/generic unauthorized with no enumeration); auth core remains independent of hex/ratelimit; hex/auth/provider wires config/env guards/providers and lifecycle (Register no I/O/Make; Boot opens providers; Shutdown cleanup) without duplicating session/web error/cors/csrf packages.
- [ ] #4 Black-box tests cover session/basic/file auth, login/logout/rotation, Argon2id+bcrypt/malformed hashes/files/permissions, default throttle/rate-limit errors, generic credential errors, middleware context/protection, provider lifecycle/selection, and architecture boundaries; focused docs updated.
- [ ] #5 No new dependencies beyond existing hash/x-crypto/crypto; gofmt/vet/build/race/arch/lint/man-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add file/basic providers/guards over auth ports and hash (Argon2id+bcrypt, fs.FS/path/bytes/string/reader). 2. Add auth session guard + Echo HTTP middleware + auth/provider config/lifecycle. 3. Wire default login throttle through hex/ratelimit and add tests/fixtures/docs; gates/review/commit.
<!-- SECTION:PLAN:END -->
