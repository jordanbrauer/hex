---
id: TASK-94
title: 'hex/ai: DeepSeek + Moonshot (Kimi) providers via fantasy openai-compat'
status: To Do
assignee: []
created_date: '2026-12-06T21:34:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - ai
  - feature
milestone: m-1
dependencies: []
ordinal: 94000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-06): add DeepSeek and Moonshot/Kimi provider drivers. Verified: charm.land/fantasy v0.35.2 ships providers/openaicompat (OpenAI-compatible APIs) with WithBaseURL, and both vendors expose OpenAI-compatible chat completions, so this is a driver addition, not a vendor SDK. Shape: one generic ai/openaicompat factory (base URL + API key from config/env) plus thin presets ai/deepseek (DEEPSEEK_API_KEY, base https://api.deepseek.com/v1, models deepseek-chat/deepseek-reasoner) and ai/moonshot (MOONSHOT_API_KEY, base https://api.moonshot.ai/v1, Kimi K2 models), each exporting the usual Factory(ctx, store) registered by name via the ai/provider Factories map (see examples/ai-lua/main.go and ai/provider.Register). Follow the ai/openai + ai/anthropic driver pattern (config namespace, env fallback, docstring, provider config defaults). Add an ADR consequence/note only if it changes ADR-0025 claims; otherwise the existing wrap ADR covers it.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 ai/openaicompat, ai/deepseek and ai/moonshot packages exist with Factory constructors, docstrings, and config namespaces (api_key/base_url/model defaults; env fallbacks DEEPSEEK_API_KEY / MOONSHOT_API_KEY).
- [ ] #2 Factories are usable through ai/provider (registered by name) and documented in the provider example/README config block.
- [ ] #3 Black-box tests cover factory construction/validation (missing key errors, base URL override) without network calls; reasoning/tool-call support is verified against fantasy openaicompat and any gaps documented.
- [ ] #4 wrapped-libraries/THIRD_PARTY_NOTICES reflect that these ride fantasy openaicompat (no new vendor SDK); ADR-0025 amended only if its claims would otherwise be false.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: replaced nonexistent app/provider/ai.go wiring point with the real Factories map / ai/provider.Register.
<!-- SECTION:NOTES:END -->
