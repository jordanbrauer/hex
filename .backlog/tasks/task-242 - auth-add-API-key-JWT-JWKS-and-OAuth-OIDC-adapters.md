---
id: TASK-242
title: 'auth: add API-key, JWT/JWKS, and OAuth/OIDC adapters'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:33:00Z'
labels:
  - future
  - icebox
  - auth
  - security
dependencies: []
ordinal: 242000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future auth transport adapters from doc-16 §13: API-key guard/provider, JWT/JWKS guard/key verification, and OAuth/OIDC adapters behind existing auth/provider and auth guard seams; preserve typed auth.Authorizer spine, canonical errors, no secrets in logs, and session/CSRF boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 API-key and JWT/JWKS guards implement auth/http guard/provider contracts with config/env, generic errors, key rotation/JWKS fetch policy, and tests; OAuth/OIDC adapter seam is defined/implemented without replacing typed authorization or adding framework-owned user schema.
<!-- AC:END -->
