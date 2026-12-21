---
id: TASK-228
title: 'auth guards and providers: session, basic, htpasswd file, and HTTP middleware'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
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
references:
  - decision-30
ordinal: 228000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build auth transport adapters per ADR-0037/doc-16: session guard using hex/session + web/session middleware; basic auth guard (HTTP Basic, TLS warning, no session/CSRF, 401+WWW-Authenticate); htpasswd-compatible hex/auth/file UserProvider+PasswordProvider parsing user:hash lines (Argon2id PHC via hex/hash and bcrypt via existing golang.org/x/crypto/bcrypt; generated files use Argon2id; comments/blank lines; accepts fs.FS/path and bytes/string/reader sources so tests/demos need no memory provider; secure perms); default login throttle via hex/ratelimit (per-IP + identifier, configurable limits, canonical rate_limited/generic unauthorized, no auth-core dependency); provider wiring/config (guards, providers, login/logout/attempt, middleware). Auth HTTP middleware sets Principal/User in context, supports Require/Optional and canonical 401; Attempt/Login/Logout use session guard/token rotation; no CSRF/session duplication outside owned packages. Add provider lifecycle and tests for session/basic/file auth, login/logout/throttle, header/cookie handling, no enumeration, malformed htpasswd/hash, provider config, architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Session guard authenticates via session cookie/user provider, rotates session on login, invalidates on logout, sets Principal+typed User in context; auth.Attempt/Login/Logout and middleware Require/Optional work with canonical errors and no user enumeration.
- [x] #2 Basic guard verifies HTTP Basic via PasswordProvider, returns 401+WWW-Authenticate, requires no session/CSRF, warns on plain HTTP/TLS config; htpasswd file provider parses standard user:hash lines from fs.FS/path or bytes/string/reader, verifies Argon2id PHC via hex/hash and bcrypt via existing x/crypto/bcrypt, handles comments/blanks/perms, and needs no separate memory provider.
- [x] #3 Login attempts are throttled by default through hex/ratelimit keyed per-IP + identifier (configurable, canonical rate_limited/generic unauthorized with no enumeration); auth core remains independent of hex/ratelimit; hex/auth/provider wires config/env guards/providers and lifecycle (Register no I/O/Make; Boot opens providers; Shutdown cleanup) without duplicating session/web error/cors/csrf packages.
- [x] #4 Black-box tests cover session/basic/file auth, login/logout/rotation, Argon2id+bcrypt/malformed hashes/files/permissions, default throttle/rate-limit errors, generic credential errors, middleware context/protection, provider lifecycle/selection, and architecture boundaries; focused docs updated.
- [x] #5 No new dependencies beyond existing hash/x-crypto/crypto; gofmt/vet/build/race/arch/lint/man-check/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add hash.ValidatePasswordHash + auth.ErrInvalidCredentials, then build hex/auth/file htpasswd provider (Argon2id+bcrypt, fs.FS/path/bytes/string/reader loaders, comments/dupes/malformed/perms, path SetPasswordHash) with embedded fixtures and black-box tests.
2. Build hex/auth/basic HTTP Basic guard (parse/verify, 401+WWW-Authenticate, TLS default/warning, no session/CSRF, Require/Optional) and hex/auth/http session guard (Attempt/Login/Logout, session rotation, CSRF hooks via sessionhttp, Require/Optional middleware, pointer-aware default throttle over hex/ratelimit) with tests.
3. Add hex/auth/provider (auth.toml/cue defaults, env overrides, session/basic/file/custom selection, lifecycle Register/Boot/Shutdown/Reload, bindings/services) with provider lifecycle/selection/reload tests.
4. Add architecture boundary tests across new packages; update wiki auth/session guide+reference, README/doc-1/CONTEXT; run gofmt/build/vet/race/arch/lint/man-check/docs-site; independent review; single commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented auth transport adapters/providers for TASK-228 only (no authz model/route integration, generators, CSRF frontend snippets, or docs/security audit sweep).

Key decisions/evidence:
- hex/auth/http: SessionGuard over hex/session + session/http with Attempt/Login/Logout, session rotation/invalidation, CSRF rotate/clear via sessionhttp hooks, Require/Optional middleware, stale-session destruction, internal-error propagation, generic ErrInvalidCredentials, and default failure-only login throttle via hex/ratelimit KeyedLimiter keyed by hashed IP+identifier (configurable limit/window/count-all/max-keys/disable). Added rate limit Tokens(key) for non-destructive admission checks. Added auth.ErrInvalidCredentials and nil WithUser clearing.
- hex/auth/basic: stateless HTTP Basic guard via PasswordProvider, 401+WWW-Authenticate, TLS default (req.TLS/IsTLS) with plain-HTTP rejection/warnings and AllowPlainHTTP for dev; no session/CSRF imports or cookies.
- hex/auth/file: htpasswd user:hash provider with FromFS/FromPath/FromBytes/FromString/FromReader, Argon2id PHC via hex/hash (ValidatePasswordHash+VerifyPassword) and bcrypt via x/crypto/bcrypt, comments/blanks/malformed/duplicate/unknown-hash handling, Unix 0600/no-symlink/perms checks, read-only non-path sources and atomic 0600 path SetPasswordHash, generic invalid-credential errors with dummy Argon2id timing equalization. No memory provider.
- hex/auth/provider: auth.toml/auth.cue defaults, direct HEX_AUTH_* env overrides, guard/provider selection (session/basic/file + custom/file), Boot-time Factory, FileMapper requiring Principal.ID==htpasswd username (ErrFileIdentityMismatch), lazy Register bindings (no I/O/Make), Boot/Reload/Shutdown lifecycle with binding reset and file reload.
- Tests: black-box _test packages, embedded testdata fixtures, architecture boundary tests for all new packages plus auth core ratelimit/adapter independence; docs/wiki guides/references, README, doc-1, CONTEXT updated.
- Review: round 1 found mapped file provider session lookup mismatch (fixed with identity enforcement + session+file+mapper tests); round 2 found HashPasswordWith/parse bounds mismatch and file username trim/# round-trip issues (fixed with shared Argon2 bounds, strict username validation, tests). No third review round per two-round cap; all gates rerun green after fixes.

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./...; go test -run '^TestArchitecture_' ./...; golangci-lint run ./... (0 issues); just lua-check; just man-check; just docs-site.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Built TASK-228 auth guards/providers/HTTP middleware/login throttle: session guard with Attempt/Login/Logout and Require/Optional middleware over hex/session/http and CSRF hooks, default per-IP+identifier hex/ratelimit login throttle, stateless Basic guard with TLS default and WWW-Authenticate, htpasswd file provider (Argon2id via hex/hash + bcrypt via x/crypto) with multiple loaders and secure permissions, and hex/auth/provider config/env/lifecycle wiring with session/basic/file/custom selection. Added shared hash validation/bounds, rate limiter Tokens accessor, auth ErrInvalidCredentials/nil clear, black-box fixtures/tests/architecture boundaries, and focused docs. Verification: gofmt clean, go build, go vet, go test -race -count=1 ./..., architecture tests, golangci-lint 0 issues, just lua-check, just man-check, just docs-site. Risks: file-backed custom FileMapper must use htpasswd username as Principal.ID (enforced); login throttle is per-process token bucket; no new dependencies.
<!-- SECTION:FINAL_SUMMARY:END -->
