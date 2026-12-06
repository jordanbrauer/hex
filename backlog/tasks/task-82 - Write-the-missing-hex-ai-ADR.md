---
id: TASK-82
title: Write the missing hex/ai ADR
status: Done
assignee: []
created_date: '2026-12-06T19:21:00Z'
updated_date: '2026-12-06T21:12:00Z'
labels:
  - docs
  - adr
  - ai
milestone: m-0
dependencies: []
ordinal: 82000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Groom finding F27. AGENTS.md requires every wrapped library to be deliberate and ADR'd, the wrapped-libraries table lists `hex/ai | charm.land/fantasy | —`, and THIRD_PARTY_NOTICES points at that table — but docs/adr stops at 0023 with nothing for `hex/ai` (fantasy dependency, Anthropic/OpenAI factories, Lua bindings). Write ADR-0025 (next free number; decision-1 now owns ADR-0024) covering scope, dependency justification, and the Lua-binding surface.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 ADR-0025 exists for hex/ai with Decision/Context/Consequences in past tense.
- [x] #2 wrapped-libraries table cites it.
- [x] #3 AGENTS.md/scope tables unchanged or updated consistently.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read ai/, ai/*/ tests, ADR-0024 house style and adr-format.md reference (research complete).
2. Write docs/adr/0025-hex-ai-wraps-charm-fantasy.md with Decision/Context/Consequences in past tense covering ownership split, fantasy rationale, driver shape, provider wiring, registry/conversation abstractions, Lua surface, config and escape hatch, plus real risks (AC1).
3. Cite 0025 in the wrapped-libraries table row for hex/ai (AC2).
4. Reconcile package roster/scope tables: cite 0025 in the plan doc roster + out-of-phase list, cite 0025 in the ai package doc comment (AC3).
5. Verify gofmt -l ., go build ./..., go vet ./..., go test -race ./... (lint deferred to CI: golangci-lint not installed).
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wrote docs/adr/0025-hex-ai-wraps-charm-fantasy.md: Decision (ownership split, why fantasy, driver shape, provider wiring, registry/conversation store, Lua surface, escape hatch), Context, Consequences with real risks (fantasy v0.x churn, indirect SDK weight, drivers not surfaced, inert ai.settings keys, memory-only ConversationStore, Lua has no streaming path, construction inside Register). Cited 0025 in wrapped-libraries, the plan-doc package roster + out-of-phase status line, and the ai package doc comment. Created TASK-91 for the two recorded deferrals per adr-format.md's tracking rule. Two independent review rounds: round 1 caught 4 blocking inaccuracies (hex/pool wrongly called Charm, agentBox embedding claim, app.Register vs app.Bootstrap, untracked deferrals); round 2 confirmed all four fixed and caught a fifth (escape-hatch taxonomy overstated); fixed and self-verified every new claim against fantasy AgentCall/AgentStreamCall and the code. Pre-existing, unreviewed-by-this-diff doc inaccuracies left alone and reported: ai/ai.go says Stream returns an incremental stream (it returns *Result) and says ErrNoDefaultAgent is returned by Default (it returns nil).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added docs/adr/0025-hex-ai-wraps-charm-fantasy.md (Decision/Context/Consequences, status Accepted) covering what hex/ai owns vs fantasy, why fantasy over hand-rolled vendor clients, the anthropic/openai Factory shape, ai/provider wiring and container keys, ToolRegistry/ConversationStore, the Lua agent module, config, and the escape hatch; cited it in the wrapped-libraries table, the plan-doc roster and out-of-phase list, and the ai package doc comment; created TASK-91 to track the two recorded deferrals (inert ai.settings keys, persistent ConversationStore). Why: hex/ai was the only wrapped package with no ADR, so the table showed a dash that THIRD_PARTY_NOTICES points consumers at. Verification: gofmt -l . clean, go build ./..., go vet ./..., go test -race ./... all pass (84 ok packages, 0 failures); golangci-lint is not installed locally so just lint/check were deferred to CI; manpages unaffected (no cobra tree change). Risks: fantasy is pre-1.0 so alias-coupled upgrades are breaking; the ADR states unimplemented surfaces explicitly rather than implying they exist.
<!-- SECTION:FINAL_SUMMARY:END -->
