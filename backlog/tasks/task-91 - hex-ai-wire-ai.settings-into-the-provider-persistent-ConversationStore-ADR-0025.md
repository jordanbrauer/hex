---
id: TASK-91
title: >-
  hex/ai: wire ai.settings into the provider + persistent ConversationStore
  (ADR-0025)
status: Done
assignee: []
created_date: '2026-12-06T21:09:00Z'
updated_date: '2026-12-06T22:01:00Z'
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
- [x] #1 ai.settings keys from ai.toml/CUE reach the default agent, or are removed from config + schema (no inert keys remain)
- [x] #2 Multi-turn history has a persistent store, or the memory-only limitation is recorded in an ADR/backlog decision
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Wire ai.settings.{temperature,max_output_tokens,top_p,top_k} into ai/provider.Register as config-derived fantasy.AgentOptions, Has-gated, consumer AgentOptions appended last; update provider/config/CUE docs.
2. Record the memory-only ConversationStore limitation in ADR-0025 (consequence + TASK-95 pointer) and update NewMemoryConversationStore + ai/lua Store docstrings and the ai-lua README.
3. Add black-box ai/provider tests (testdata config + fake fantasy.Provider capturing the resolved fantasy.Call): settings applied, unset top_p/top_k not applied, consumer AgentOptions override.
4. Verify gofmt -l ., go build ./..., go vet ./..., go test -race ./...; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
AC#2 is satisfied by an ADR-0025 consequence note pointing at TASK-95 plus provider/doc wording; do not build a store in this ticket.

Wired ai.settings into the default agent (AC#1): ai/provider.Register now appends fantasy.WithTemperature/WithMaxOutputTokens/WithTopP/WithTopK options derived from ai.settings, each gated on config.Store.Has so only keys the merged config carries are applied. Framework ai.toml seeds temperature=0.7 and max_output_tokens=4096; top_p/top_k stay unset unless a consumer config sets them. Options are appended after the system-prompt/tools options and before Provider.AgentOptions, so consumer options win (fantasy NewAgent applies options in order; per-call ai.Call fields still win via cmp.Or in fantasy prepareCall). AC#2 is satisfied by recording the memory-only limitation in ADR-0025 (consequence + tracker + escape hatch) pointing at TASK-95; the ConversationStore interface is unchanged and no store was built. Docs also updated: provider package/field comments, ai.toml/ai.cue, scaffolded config/ai.toml + provider templates, ai.NewMemoryConversationStore / ai/lua.Bindings.Store / ai/lua/provider.Store docstrings, examples/ai-lua README.

Tests: new black-box provider_test (ai/provider/provider_test.go) boots the real config + ai providers via hextest with a fake fantasy.Provider (Factory seam) and asserts on the fantasy.Call the LanguageModel receives. Embedded testdata scenarios: settings (all four keys), defaults (framework seeds applied, top_p/top_k nil), zero (explicit 0.0/0 applied as non-nil), partial (consumer temperature only, framework max inherited). Also asserts ai.Default() is the built agent, consumer AgentOptions override config, and per-call Call fields override both. Two independent reviewers: round 1 PASS/PASS 0 blocking; round 2 PASS/PASS 0 blocking, 6/6 mutation probes caught (no settingsOptions, unconditional apply, truthiness instead of Has, wrong option order, missing SetDefault, wrong config source order).

Verification: gofmt -l . clean; go build ./...; go vet ./...; go test -race -count=1 ./... (85 ok packages, 0 fail); go run ./cmd/hex gen-man + git diff --exit-code -- docs/man clean; scaffolded a temp app with the built CLI (--ai openai) and confirmed the generated config/ai.toml documents [settings]. golangci-lint unavailable locally, so just lint/check deferred to CI.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: ai/provider wires ai.settings into the constructed agent (four fantasy AgentOptions, Has-gated, consumer AgentOptions last); ADR-0025 records the wired defaults and the deliberate memory-only ConversationStore limitation tracked by TASK-95; ConversationStore/Lua/example docstrings state the limitation; provider config/CUE/scaffold comments document [settings]; new black-box ai/provider tests with testdata scenarios prove applied/unset/zero/partial/override behaviour.
Why: ADR-0025's two open consequences — inert ai.settings keys and an apparently-unqualified in-memory store — are now settled per owner decisions (wire the keys; defer persistent drivers to TASK-95 without changing the interface).
Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./... all pass (85 ok packages); manpages clean; scaffolder render verified; golangci-lint deferred to CI. Two reviewer rounds: 0 blocking findings.
Risks: apps that never set [settings] now inherit temperature=0.7 and max_output_tokens=4096 from the framework seed instead of vendor defaults (recorded in the ADR); fantasy is pre-1.0 and the option helpers are raw fantasy APIs.
<!-- SECTION:FINAL_SUMMARY:END -->
