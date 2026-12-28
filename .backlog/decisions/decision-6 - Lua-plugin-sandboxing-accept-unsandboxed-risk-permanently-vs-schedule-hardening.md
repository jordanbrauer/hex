---
id: decision-6
title: 'Lua plugin sandboxing: accept unsandboxed risk permanently vs schedule hardening'
date: '2026-12-04T21:05:00Z'
status: accepted
---
## Context

ADR-0017 shipped `.hex/command/` Lua/Teal/Fennel plugin discovery with
explicitly no sandboxing: plugins run with the full `hex/lua` environment,
including any bound modules (db, queue, config…). The static-analysis audit
(doc-4) independently flags the embedded Lua runtime + REPL as an
arbitrary-code-execution surface worth dataflow scrutiny. Today the threat
model is "plugins are your own repo's code," which is reasonable — but it
is undocumented outside the ADR and unexamined for the REPL/plugin
boundary.

Linked work: TASK-28.

## Decision

**Option 1 for 1.0 — accept the unsandboxed posture and document it;
sandboxing is scheduled as post-1.0 work (TASK-86), not dropped.**

The threat model is stated explicitly in the `lua/plugin` package docs and
in SECURITY.md: `.hex/command/` scripts are trusted, repo-local code with
the same authority as a Makefile, git hook or test helper — they run with
the full `hex/lua` environment (`os`, `io`, `require`) plus every module the
app preloads.

Tripwire: any mechanism that loads Lua which is *not* repo-local —
third-party generator install, config-publish flow, remote plugins — is
blocked on TASK-86 landing first. Sandbox mode is scoped there as the
opt-in restricted environment (no `os`/`io`, explicit per-plugin module
capabilities), with the caveat that Go bindings remain the dominant
surface and must be limited per plugin, not just the Lua stdlib.

Rejected for now: option 2 as immediate work — gopher-lua sandboxing is
partial by construction, and the doc gap was the real defect.

## Consequences

- **Amended 2026-12-28 by decision-37/ADR-0038:** the trusted-code posture
  covers project `.hex/` Lua (app command plugins) and the user extension root
  `<UserConfigDir>/hex/` (CLI command plugins and CLI-only custom generators).
  The tripwire above no longer blocks user-dir local discovery; TASK-86 remains
  optional post-1.0 sandbox work. Docs and `SECURITY.md` must reflect this
  scope when the shared discovery loader lands.
- TASK-28 implements the documentation + SECURITY.md scope and closes.
- TASK-86 tracks sandbox mode (icebox, post-1.0) with the tripwire written
  into its description; it must not be used to justify loading untrusted
  Lua beforehand.
- Future plugin discovery features must cite this record when asking for
  untrusted code paths.
