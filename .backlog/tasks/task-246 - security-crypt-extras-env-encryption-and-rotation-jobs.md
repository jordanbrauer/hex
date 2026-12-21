---
id: TASK-246
title: 'security: crypt extras, env encryption, and rotation jobs'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - future
  - icebox
  - security
  - crypt
milestone: m-24
dependencies: []
references:
  - decision-30
ordinal: 246000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future security/crypt work from doc-16 §13: env-file encryption, crypt Lua module and CLI encrypt/decrypt helper, key rotation/re-encryption jobs, plus key/config UX review. Reuse hex/crypt keyring/versioned envelopes and crypt/provider lifecycle; never expose plaintext/keys in errors/logs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Env-file encryption plus crypt Lua module and CLI encrypt/decrypt helper.
- [ ] #2 Key rotation/re-encryption jobs and key/config UX review reusing the keyring/versioned envelopes and provider lifecycle.
- [ ] #3 No plaintext or keys in errors/logs.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: split mega-AC into per-capability ACs.
<!-- SECTION:NOTES:END -->
