---
id: TASK-86
title: Sandbox mode for Lua plugins (post-1.0, icebox)
status: To Do
assignee: []
created_date: '2026-12-06T20:01:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - icebox
  - security
  - lua
milestone: m-1
dependencies: []
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
documentation:
  - decision-37
  - doc-19
ordinal: 86000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from decision-6 as amended by decision-37/ADR-0038: design an opt-in restricted hex/lua environment for trusted local extension roots — project .hex/ (app command plugins) and <UserConfigDir>/hex/ (CLI generators and temporary CLI command plugins). Default remains unsandboxed/trusted local until this ships; sandbox is optional post-1.0 hardening, not a gate on user-dir local extensions. Any mechanism loading untrusted/remote third-party Lua (registries, downloaded generators/plugins, config-publish fetches) must land with or after this sandbox.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Sandbox is opt-in; default trusted local extension execution (project and user .hex roots) is unchanged.
- [ ] #2 os/io are unavailable unless a plugin declares the capability.
- [ ] #3 Go module bindings are restricted per plugin, not just the Lua stdlib.
- [ ] #4 Docs (lua/plugin, SECURITY.md, decision-6 amendment, threat model/reference pages) state the trusted project/user roots and the remote/third-party boundary honestly, including what sandbox cannot contain.
<!-- AC:END -->
