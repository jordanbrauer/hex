---
id: TASK-246
title: 'security: crypt extras, env encryption, and rotation jobs'
status: To Do
assignee: []
created_date: '2026-12-19T17:33:00Z'
updated_date: '2026-12-19T17:34:00Z'
labels:
  - future
  - icebox
  - security
  - crypt
dependencies: []
ordinal: 246000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Future security/crypt work from doc-16 §13: env-file encryption, crypt Lua module and CLI encrypt/decrypt helper, key rotation/re-encryption jobs, plus key/config UX review. Reuse hex/crypt keyring/versioned envelopes and crypt/provider lifecycle; never expose plaintext/keys in errors/logs.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Env-file encryption, crypt Lua/CLI helpers, and key rotation/re-encryption jobs have design/tests for previous-key decryption, context/tamper rejection, redaction, and generated-app integration without adding a second crypto core.
<!-- AC:END -->
