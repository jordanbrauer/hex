---
id: TASK-224
title: 'crypt: AEAD keyring, key config/provider, and key generate command'
status: To Do
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T22:16:00Z'
labels:
  - crypt
  - security
  - infra
milestone: m-20
dependencies: []
ordinal: 224000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Build the security infrastructure foundation hex/crypt + hex/crypt/provider per ADR-0037/doc-16: AES-256-GCM AEAD with crypto/rand nonces, versioned key IDs and current/previous key rotation ring, associated-data context, string/bytes/JSON encrypt/decrypt helpers, no raw key exposure/no hand-rolled crypto; canonical errors for invalid keys/payload/context/tamper; config/env provider loading HEX_APP_KEY + previous keys with validation/redaction and lifecycle; key generate command factory for generated apps (`myapp key generate`, mounted by the generated app/provider rather than a global hex CLI command; 32-byte base64url key, explicit --write without silent overwrite, no secrets in argv/logs). Reuse hex/hash for passwords (salts internal, untouched), hex/id/crypto-rand; no new dependencies. Add tests for round-trip/rotation/context/tamper/errors/config/redaction/CLI and architecture boundaries.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 hex/crypt implements AES-256-GCM AEAD with random nonces, versioned keyring/current+previous rotation, associated-data context, string/bytes/JSON helpers, canonical error mappings, and no raw key exposure.
- [ ] #2 hex/crypt/provider loads/validates HEX_APP_KEY + previous keys from config/env/secret manager, redacts keys from diagnostics/logs, and follows provider lifecycle without I/O in Register.
- [ ] #3 Key command factory builds the generated-app `myapp key generate` command (not a global scaffolder command): generates a secure 32-byte base64url key, prints safely, supports explicit --write without silent overwrite/backups, and never accepts secrets via argv or logs them.
- [ ] #4 Tests cover round-trip/rotation/context mismatch/tamper/randomness/error taxonomy/config/provider lifecycle/key generate behavior; no password salt API; docs/package docs updated; architecture boundaries hold.
- [ ] #5 No new dependencies beyond stdlib/existing; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement hex/crypt AEAD/keyring/context/errors and tests. 2. Add crypt/provider config/env keyring loading + redaction + lifecycle. 3. Add key generate command factory and safety tests. 4. Update focused docs/package docs and run gates/review/commit.
<!-- SECTION:PLAN:END -->
