---
id: TASK-276
title: hex make generator scaffold for static and scripted custom generators
status: To Do
assignee: []
created_date: '2026-12-28T19:50:00Z'
updated_date: '2026-12-28T19:53:00Z'
labels:
  - scaffolder
  - lua
milestone: m-26
dependencies:
  - TASK-274.1
  - TASK-274.2
  - TASK-275.2
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/app/command/make
  - cmd/hex/domain/generator
  - lua/provider/config/repl.toml
documentation:
  - doc-19
  - decision-37
priority: medium
type: feature
ordinal: 291000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the built-in scaffolder for custom generators. It writes only .hex/generator/<id>/ in the resolved project root, never app providers or command roots. Default is a static blueprint; --script adds a dialect entrypoint with config/repl.toml best-effort lookup. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Default static scaffold writes .hex/generator/<id>/blueprint.toml and tmpl/ using the TASK-274.1 manifest/data schema; the result is immediately discoverable and invocable via hex make <id> (dry-run then real render) with no app files edited.
- [ ] #2 --script writes a metadata-only blueprint.toml plus run.lua|run.tl|run.fnl; -D/--dialect accepts canonical lua|teal|fennel only, rejects invalid values and use without --script; generated script entrypoint follows the TASK-275.2 dialect rules.
- [ ] #3 Bare --script reads project config/repl.toml mode when present and valid; absent file falls back silently to lua, while unreadable/invalid file warns and falls back to lua; fresh REPL-enabled apps ship mode=fennel so bare --script selects fennel; no app config layering/env overrides are replicated.
- [ ] #4 Id validation/path safety and reserved/colliding ids (including generator and built-in make names) are enforced; existing make flags (dry-run, force, JSON output), overwrite, and no-partial-scaffold semantics apply; tests cover static/scripted scaffolds, dialect resolution, immediate invocation, failures, and CLI help/manpage updates.
<!-- AC:END -->
