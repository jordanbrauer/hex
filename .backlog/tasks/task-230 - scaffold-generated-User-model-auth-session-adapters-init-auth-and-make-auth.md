---
id: TASK-230
title: >-
  scaffold: generated User model, auth/session adapters, init --auth and make
  auth
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T21:39:00Z'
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
ordinal: 230000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Implement auth scaffolding per ADR-0037/doc-16 reusing the generator engine/model/migration blueprints: hex init --auth and hex make auth (standalone) generate app-owned domain/user as a safe hex/model (password_hash persisted but hidden from httpx/lua/cli/public projections; default CRUD actions/projections disabled, app can opt into admin profile later), raw SQL users migration reused once via model/migration generator, SQLite/Postgres auth repository adapter implementing UserProvider[T]/PasswordProvider[T] over hex/db+hash, app/provider/auth.go + config/auth.toml (session guard/user provider/session store/key command wiring), login/logout/me handlers/routes/middleware, sessions migration when DB, optional basic/file guard selection flags (file can emit users.htpasswd), key generate command mount. Preserve generated code ownership/markers; no framework runtime user table/assets; no duplicate migrations; tests scaffold compile/boot/auth flows/login/logout/session/user model hidden fields/no default user CRUD endpoints.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex init --auth and hex make auth reuse the generator service/blueprints and produce app-owned safe User model + migration + SQL adapter + auth provider/config + login/logout/me handlers/routes/middleware + session migration/key command mount.
- [ ] #2 Generated User model persists password_hash but hides it from all public projections and disables default CRUD actions/endpoints unless opted in; auth repo implements FindByID/Authenticate/SetPasswordHash using hex/db + hex/hash without duplicate migration/schema.
- [ ] #3 Generated config/provider wires session guard, session store selection, crypt key generate, authentication middleware and authz abilities examples; no app is generated with app/repl scripts or framework-embedded user table/assets; markers preserved.
- [ ] #4 Generated app tests compile/boot/run auth flows (login/logout/me/session rotation/basic or file options where configured, file users.htpasswd where selected), verify no user CRUD exposure/password leak/default roles schema, custom provider path remains supported; docs/scaffold templates updated.
- [ ] #5 No new dependencies beyond existing; gofmt/vet/build/race/arch/lint/man-check/docs-site/example checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Design auth blueprint/generator templates using existing model/migration/generator primitives. 2. Implement safe generated User model/adapter/provider/config/handlers/wiring and flags. 3. Add scaffold tests/goldens for init --auth/make auth and runtime flows; docs; gates/review/commit.
<!-- SECTION:PLAN:END -->
