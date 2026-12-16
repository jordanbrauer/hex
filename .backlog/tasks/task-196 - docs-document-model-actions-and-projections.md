---
id: TASK-196
title: 'docs: document model, actions, and projections'
status: To Do
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-16T21:58:00Z'
labels:
  - docs
  - model
milestone: m-14
dependencies:
  - TASK-99
  - TASK-100
  - TASK-101
  - TASK-192
  - TASK-193
  - TASK-194
  - TASK-195
ordinal: 196000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Update user-facing documentation for the implemented model/operation layer: docs/wiki reference for models, tags/reflection, actions/hooks/transactions, repository ports/hexagonal layout, make model, HTTP/OpenAPI (no Huma), Lua/REPL, CLI, MCP, CONTEXT glossary, README/AGENTS/scaffold docs, and CLI reference/manpages. Keep resource terminology out; document Model and httpx tags.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 docs/wiki includes model reference/guides covering Model naming, model/httpx/lua/cli/db/validate tags, declarative primary IDs, field/relation/transient rules, Laravel naming, provider/catalog registration, default actions/options, hooks/transactions/policy seam, and no json/yaml/toml coupling.
- [ ] #2 Surface docs cover Echo HTTP/programmatic OpenAPI 3.1 (no Huma), Lua/REPL descriptors/Teal stubs, Cobra CLI, MCP model tools, and the consumer example; docs distinguish mixins/scripts vs Models and preserve view/docs pipeline docs.
- [ ] #3 CONTEXT.md glossary and README/AGENTS/scaffold docs updated with Model/action/repository terminology; legacy resource wording absent from active docs; docs/wiki links/search/graph/site build green.
- [ ] #4 CLI reference/manpages regenerated for make model and model commands; no stale Huma/model-descriptor instructions remain in active docs.
- [ ] #5 just docs-site/example-site/lint/race pass and docs links checked.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit current references/guides and add Model architecture pages. 2. Update CONTEXT/README/AGENTS/scaffolds/examples and CLI docs. 3. Regenerate manpages and verify docs links/search/graph. 4. Run docs-site/example-site/check gates.
<!-- SECTION:PLAN:END -->
