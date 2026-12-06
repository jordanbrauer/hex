---
id: TASK-91
title: >-
  hex/ai: wire ai.settings into the provider + persistent ConversationStore
  (ADR-0025)
status: To Do
assignee: []
created_date: '2026-12-06T21:09:00Z'
updated_date: '2026-12-06T21:53:00Z'
labels:
  - ai
milestone: m-0
dependencies: []
ordinal: 91000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up to ADR-0025 consequences. Two gaps recorded there are currently untracked: (1) ai/provider/config/ai.toml + ai.cue declare ai.settings.{temperature,max_output_tokens,top_p,top_k} (and seed temperature=0.7, max_output_tokens=4096 in TOML) but hex/ai/provider never reads that block — the built agent only receives system_prompt + tools, so the keys are inert; (2) the only ConversationStore implementation is in-process memory, so multi-turn history in the Lua agent module is lost on restart and not shared across instances, with no trimming/token budget. Decide and implement: either thread ai.settings through ai/provider.Provider into the agent (AgentOptions or per-call defaults), or delete the inert keys; and either ship a persistent store (hex/ai/sqlite or hex/db-backed) or record the deliberate limitation. Cite ADR-0025 and update the wrapped-libraries/README surface if new packages land.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 ai.settings keys from ai.toml/CUE reach the default agent, or are removed from config + schema (no inert keys remain)
- [ ] #2 Multi-turn history has a persistent store, or the memory-only limitation is recorded in an ADR/backlog decision
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC#2 is satisfied by an ADR-0025 consequence note pointing at TASK-95 plus provider/doc wording; do not build a store in this ticket.
<!-- SECTION:NOTES:END -->
