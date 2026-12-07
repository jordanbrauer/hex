---
id: TASK-125
title: 'lua: migrate the ai bindings to a module descriptor (agent -> ai)'
status: To Do
assignee: []
created_date: '2026-12-07T19:28:00Z'
updated_date: '2026-12-07T20:54:00Z'
labels:
  - lua
  - breaking
milestone: m-8
dependencies:
  - TASK-102
  - TASK-103
  - TASK-115
  - TASK-123
ordinal: 125000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Split out of TASK-104 (2026-12-07). Migrate hex/ai/lua to the decision-18 descriptor: New(bindings) *lua.Module, rename the Lua module from `agent` to `ai` (no compatibility alias; clean break), functions ask/tools/forget with options tables decoded via Call.Decode, conversation Store, mutex/context behavior preserved, uniform (value, err) tuple. No LSP/Loader/TypeStub triples; generated stub + catalog entry; provider install in Register soft no-op without a shared lua environment. Update docs and tests; Teal type-check; hex.3.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 ai/lua exposes New(bindings) *lua.Module; require("ai") works and require("agent") is removed (no alias).
- [ ] #2 ask/tools/forget preserve their behavior except the documented tuple/error convention; options use Call.Decode.
- [ ] #3 Generated stub via catalog; just lua-check clean; Teal check; black-box tests.
- [ ] #4 Provider installs at Register and no-ops without a shared lua env; docs updated.
- [ ] #5 gofmt/vet/race/examples/lint green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Design at pickup (2026-12-07): module name is `ai` (no `agent` alias). ask(conversation_id, text, opts?) where opts decodes via Call.OptDecode(..., conv.IgnoreUnknown()) into a struct with *float64 Temperature/TopP, *int64 MaxTokens and []string Tools (preserve the current tolerance for extra keys); tools() returns (table, nil); forget() returns (true, nil)/(nil, msg); ask returns (response, nil) with response {text, usage{input_tokens,output_tokens,total_tokens}, steps}. On a history-save failure, log a warning and still return the response (do not return a value together with an error under the uniform tuple). Preserve Mutex/Context/Store semantics and provider Register wiring; generated stub + catalog; update ADR-0025 examples/references and examples/ai-lua to require("ai").
<!-- SECTION:NOTES:END -->
