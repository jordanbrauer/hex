---
id: TASK-230
title: >-
  scaffold: generated User model, auth/session adapters, init --auth and make
  auth
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - scaffolder
  - auth
  - model
  - security
  - feature
milestone: m-20
dependencies:
  - TASK-224
  - TASK-225
  - TASK-228
  - TASK-229
references:
  - decision-30
ordinal: 230000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement auth scaffolding per ADR-0037/doc-16 reusing the generator engine/model/migration blueprints: hex init --auth and hex make auth (standalone) generate app-owned domain/user as a safe hex/model (password_hash persisted but hidden from httpx/lua/cli/json/public projections; default CRUD actions/projections disabled, app can opt into admin profile later), raw SQL users migration reused once via model/migration generator, SQLite/Postgres auth repository adapter implementing UserProvider[T]/PasswordProvider[T] over hex/db+hash, app/provider/auth.go + config/auth.toml (session guard/user provider/session store/key command wiring), login/logout/me handlers/routes/middleware, an app CLI `user create` command, sessions migration when DB, optional `--roles` flag adding a simple claim column (no normalized RBAC tables), optional basic/file guard selection flags (file can emit users.htpasswd with Argon2id PHC), and generated-app `myapp key generate` command mount. Default flows are login/logout/me + CLI user create; no self-registration/change-password/reset UI in m-20. Preserve generated code ownership/markers; no framework runtime user table/assets; no duplicate migrations; tests scaffold compile/boot/auth flows/login/logout/me/user create/session/user model hidden fields/no default user CRUD endpoints.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 hex init --auth and hex make auth reuse the generator service/blueprints and produce app-owned safe User model + migration + SQL adapter + auth provider/config + login/logout/me handlers/routes/middleware + app `user create` CLI + generated-app `myapp key generate` command + session migration; no self-registration/change-password UI.
- [x] #2 Generated User model persists password_hash but hides it from all public projections/serializers and disables default CRUD actions/endpoints unless opted in; auth repo implements FindByID/Authenticate/SetPasswordHash using hex/db + hex/hash without duplicate migration/schema; optional --roles flag adds a simple claim column without normalized RBAC tables.
- [x] #3 Generated config/provider wires session guard, session store selection, crypt key generate, authentication middleware and authz ability examples; no app is generated with app/repl scripts or framework-embedded user table/assets; markers preserved; basic/file guard selection can emit users.htpasswd.
- [x] #4 Generated app tests compile/boot/run auth flows (login/logout/me/user create/session rotation/basic or file options where configured, optional roles claim), verify no user CRUD exposure/password leak/default user_roles schema, custom provider path remains supported; docs/scaffold templates updated.
- [x] #5 No new dependencies beyond existing; gofmt/vet/build/race/arch/lint/man-check/docs-site/example checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extend generator Service (mode-aware render) and crypt provider optional-missing-key for generated app key generate.
2. Add auth blueprint/templates and shared make/auth generator with preflight, markers, migrations, roles/guards, htpasswd.
3. Wire init --auth flags/scaffold and make auth command; generate safe User model, SQL auth repo, auth provider/config/routes, user create CLI, key command mount.
4. Add black-box scaffold + generated-app runtime tests (session/login/logout/me/user create/rotation/roles/basic/file/key/authz/no user CRUD).
5. Update focused docs/manpages, run gates, review, commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented shared make/auth generator (auth blueprint + templates) used by hex init --auth and hex make auth. Generates auth-safe domain/user model (hidden password_hash, optional --roles JSON claim, model.WithoutDefaultActions), single users/sessions migrations, SQL auth repository implementing auth.UserProvider/PasswordProvider over database/sql+hex/hash, app/provider/auth.go (session/basic/file guard, crypt key generate with AllowMissingKey, example Authorizer, /login /logout /me handlers + middleware + CSRF), config/auth.toml wired into config sources, user create CLI with stdin/hidden-prompt password and file htpasswd support (0600 Argon2id, gitignored), and key generate command mount. Preflight/conflict/idempotent rerun tested. Generated-app runtime tests cover session login/logout/me/CSRF/session rotation, --roles claim + 401/403 abilities, basic and file guards (including no-DB file sessions), key generate, CLI user create, hidden fields/no user CRUD/no user_roles, and custom provider replacement. Docs/wiki/man/init help/AGENTS/README updated. Gates: gofmt clean, go build, go vet, go test -race -count=1 ./..., architecture tests, golangci-lint 0 issues, lua-check, docs-site, example-site, examples; gen man produces only the pending docs/man working-tree change (man-check passes once staged/committed). Reviewer verdict: 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added auth blueprint/templates and shared make/auth generator; wired hex init --auth/--guard/--roles and hex make auth; extended generator Service with RenderFileMode and crypt/provider with AllowMissingKey; added scaffold and generated-app runtime/CLI/HTTP tests; updated docs, generated manpages, and scaffold templates/README/AGENTS. Why: deliver app-owned generated User/auth/session scaffolding per ADR-0037/doc-16 without framework-owned user tables or UI flows. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., TestArchitecture_* pass, golangci-lint 0 issues, just lua-check, just docs-site, just example-site, just examples; independent review 5/5 ACs PASS with 0 blocking findings. Risks/follow-ups: CSRF frontend template snippets remain TASK-231 and full auth/security docs audit remains TASK-232; generated auth apps without frontend snippets need a CSRF token source for browser login forms.
<!-- SECTION:FINAL_SUMMARY:END -->
