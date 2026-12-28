---
id: TASK-275.1
title: 'lua: add descriptor-backed console module and non-interactive bindings'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - lua
milestone: m-26
dependencies:
  - TASK-273.2
  - TASK-273.3
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - tui/console
  - lua/plugin
  - gen/framework
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-275
priority: high
type: feature
ordinal: 301000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the shared descriptor-backed console Lua module and the prompt/stream/flag plumbing needed by generator scripts and command plugins. Delegate to the tui/console layer, route prompts/status to stderr, and make non-interactive behavior explicit. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A descriptor-backed console module provides ask/confirm/secret/choose/select and output/status helpers matching tui/console semantics, with Params/Returns metadata; its package location and CLI-local-vs-framework catalogue/stub/manpage strategy are explicit and tested so app hex gen lua only exposes app-shared modules.
- [ ] #2 Non-interactive and confirmation flags are defined and wired on generator/make and command-plugin commands: --non-interactive makes prompt calls return console.ErrNonInteractive (documented as a value error, no hang) and --yes bypasses overwrite/preflight confirmations only; --force/--yes/overwrite precedence is documented and tested.
- [ ] #3 Prompts and status route to stderr while --format json/text stdout stays clean; tui/console/CLI plumbing handles cmd streams and tests cover interactive/non-interactive/yes/JSON cases without requiring a TTY.
- [ ] #4 The module is auto-preloaded per invocation for generator scripts and both command-plugin runtimes (CLI user-root legacy plugins and generated-app project plugins), bound to the active command/format/streams; missing preload on unrelated Lua environments is tested.
<!-- AC:END -->
