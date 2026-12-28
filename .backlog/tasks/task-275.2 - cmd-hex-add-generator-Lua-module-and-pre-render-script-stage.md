---
id: TASK-275.2
title: 'cmd/hex: add generator Lua module and pre-render script stage'
status: To Do
assignee: []
created_date: '2026-12-28T19:53:00Z'
labels:
  - lua
  - scaffolder
milestone: m-26
dependencies:
  - TASK-274.1
  - TASK-274.2
  - TASK-274.3
  - TASK-275.1
references:
  - docs/adr/0038-cli-only-generators-and-unified-hex-discovery.md
  - cmd/hex/domain/generator
  - lua
  - gen/framework
documentation:
  - doc-19
  - decision-37
parent_task_id: TASK-275
priority: high
type: feature
ordinal: 302000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Add the descriptor-backed generator Lua module and execute run.{lua,tl,fnl} as an optional pre-render stage over the manifest plan, including plan mutations, per-call template data, validation, and dry-run reporting. Per decision-37/ADR-0038/doc-19.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Scripts execute after manifest parse/base data and before render/preflight: exact generator module API defines template-data mutation, skip by stable id or template path, file(template,target,data?) and wire{...} addition, per-call Lua table -> map[string]any conversion/merge precedence, deterministic action ordering, and template/target path containment; no hidden global data table.
- [ ] #2 Entrypoint rules are enforced: at most one run.{lua,tl,fnl}, dialect dispatch by extension, script-only generators with no manifest files/wires work; script errors/unknown ids/invalid paths abort before any write naming the script/entry, and scripts cannot write directly.
- [ ] #3 Dry-run behavior is explicit and tested (including whether scripts/prompts execute and how added/skipped actions report); non-interactive scripts surface console.ErrNonInteractive; successful scripts merge additions with manifest actions through the existing preflight/gofmt/wire/no-partial engine.
- [ ] #4 The generator module is descriptor-backed with chosen package/catalogue location, Params/Returns metadata, generated Teal stub/manpage coverage, and tests across Lua/Teal/Fennel entrypoints plus catalogue drift checks.
<!-- AC:END -->
