---
id: TASK-242
title: 'auth: add API-key, JWT/JWKS, and OAuth/OIDC adapters'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - auth
  - security
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 242000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future auth transport adapters from doc-16 §13: API-key guard/provider, JWT/JWKS guard/key verification, and OAuth/OIDC adapters behind existing auth/provider and auth guard seams; preserve typed auth.Authorizer spine, canonical errors, no secrets in logs, and session/CSRF boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 API-key guard/provider implements auth/http contracts with config/env, generic errors, and tests.
- [ ] #2 JWT/JWKS guard with key verification, rotation/JWKS fetch policy, and tests.
- [ ] #3 OAuth/OIDC adapter seam defined/implemented without replacing the typed auth.Authorizer spine or adding framework-owned user schema; no secrets in logs.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: absorbed TASK-22 scope (JWT/OAuth adapters); password helpers remain in hex/hash.

Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
