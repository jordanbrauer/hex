---
id: decision-6
title: 'Lua plugin sandboxing: accept unsandboxed risk permanently vs schedule hardening'
date: '2026-12-04T21:05:00Z'
status: proposed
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

Pending. Options:

1. **Accept and document.** Threat model is trusted repo-local code, same as
   a Makefile or git hook. Write it down in the plugin docs + SECURITY.md
   scope. Pros: honest, zero engineering. Cons: if a future feature (e.g.
   `hex install` of third-party generators, doc-2's config-publish flow)
   ever loads *untrusted* Lua, the default is unsafe.
2. **Schedule hardening.** Restricted `lua.LState` profiles (no os/io
   modules by default, opt-in capabilities per plugin via config.toml).
   Pros: safe foundation before any third-party plugin story lands.
   Cons: gopher-lua sandboxing is partial by nature (Go-side bindings are
   the real surface); non-trivial design work.

## Consequences

Until decided, TASK-28 stays open and the security posture of
`.hex/command/` is implicit rather than documented.
