---
id: TASK-224
title: 'crypt: AEAD keyring, key config/provider, and key generate command'
status: Done
assignee: []
created_date: '2026-12-18T21:38:00Z'
updated_date: '2026-12-18T23:05:00Z'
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
- [x] #1 hex/crypt implements AES-256-GCM AEAD with random nonces, versioned keyring/current+previous rotation, associated-data context, string/bytes/JSON helpers, canonical error mappings, and no raw key exposure.
- [x] #2 hex/crypt/provider loads/validates HEX_APP_KEY + previous keys from config/env/secret manager, redacts keys from diagnostics/logs, and follows provider lifecycle without I/O in Register.
- [x] #3 Key command factory builds the generated-app `myapp key generate` command (not a global scaffolder command): generates a secure 32-byte base64url key, prints safely, supports explicit --write without silent overwrite/backups, and never accepts secrets via argv or logs them.
- [x] #4 Tests cover round-trip/rotation/context mismatch/tamper/randomness/error taxonomy/config/provider lifecycle/key generate behavior; no password salt API; docs/package docs updated; architecture boundaries hold.
- [x] #5 No new dependencies beyond stdlib/existing; gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Implement hex/crypt AES-256-GCM keyring, context/AAD, bytes/string/JSON helpers, canonical errors, redaction, and black-box tests.
2. Add hex/crypt/provider config/env/KeySource precedence, Boot validation/binding, Shutdown, redaction, and lifecycle tests.
3. Add app-owned key generate command factory with 0600 atomic --write/no-overwrite/--force behavior and safety tests.
4. Update focused docs/wiki reference+guide, README/CONTEXT/doc-1, then run fmt/build/vet/race/arch/lint/docs-site gates and independent review.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built hex/crypt (AES-256-GCM via crypto/aes + crypto/cipher, crypto/rand 12-byte nonces, hxc1 envelope, current/previous keyring, WithContext/WithAAD, bytes/string/JSON helpers, canonical crypt.* errors, redacted Key/Keyring formatting) and hex/crypt/provider (embedded crypt.toml/cue, KeySource > HEX_APP_KEY/HEX_APP_KEY_PREVIOUS > crypt.key/crypt.previous precedence, lazy Register binding, Boot validation/bind, Shutdown, redacted Provider formatting/JSON/logs, app-owned KeyCommand/KeyGenerateCommand with 32-byte v1 base64url, atomic 0600 --write, no silent overwrite/backups, --force opt-in, no secret args/flags/logs).
Evidence: crypt and provider black-box tests cover round-trip/rotation/context mismatch/tamper/nonces/errors/redaction/config precedence/lifecycle/key command; architecture tests enforce core stdlib+errors-only and provider transport/domain-free; cmd/hex root test proves key command is not global. Docs: reference/crypt.md, guides/secrets-and-app-keys.md, README, CONTEXT, AGENTS, doc-1. Gates: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., architecture tests, golangci-lint 0 issues, man/lua checks clean, just docs-site passed. Independent review (3 verification passes) fixed Keyring value formatting leak and Provider value formatting/JSON redaction; final verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added hex/crypt and hex/crypt/provider with tests/testdata, focused docs/wiki reference+guide, README/CONTEXT/AGENTS/doc-1 entries, plus a cmd/hex root regression test. Why: establish the transport-free AEAD keyring and app key management foundation per ADR-0037/doc-16. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., TestArchitecture_* pass, golangci-lint 0 issues, man/lua drift checks clean, just docs-site passes; independent final review 5/5 ACs PASS, 0 blocking findings. Risks: key generate currently emits the default v1 ID; rotation to a distinct ID uses crypt.GenerateKey(id)/secret manager (noted in guide).
<!-- SECTION:FINAL_SUMMARY:END -->
