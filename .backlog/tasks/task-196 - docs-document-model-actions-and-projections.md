---
id: TASK-196
title: 'docs: document model, actions, and projections'
status: Done
assignee: []
created_date: '2026-12-16T21:58:00Z'
updated_date: '2026-12-17T00:28:00Z'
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
- [x] #1 docs/wiki includes model reference/guides covering Model naming, model/httpx/lua/cli/db/validate tags, declarative primary IDs, field/relation/transient rules, Laravel naming, provider/catalog registration, default actions/options, hooks/transactions/policy seam, and no json/yaml/toml coupling.
- [x] #2 Surface docs cover Echo HTTP/programmatic OpenAPI 3.1 (no Huma), Lua/REPL descriptors/Teal stubs, Cobra CLI, MCP model tools, and the consumer example; docs distinguish mixins/scripts vs Models and preserve view/docs pipeline docs.
- [x] #3 CONTEXT.md glossary and README/AGENTS/scaffold docs updated with Model/action/repository terminology; legacy resource wording absent from active docs; docs/wiki links/search/graph/site build green.
- [x] #4 CLI reference/manpages regenerated for make model and model commands; no stale Huma/model-descriptor instructions remain in active docs.
- [x] #5 just docs-site/example-site/lint/race pass and docs links checked.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Audit docs/wiki, CONTEXT, README, AGENTS, scaffolds, examples, and model APIs for gaps and stale Huma/resource/model-descriptor wording.
2. Add model reference pages (core, HTTP/OpenAPI, Lua, MCP, CLI) and a model-first guide covering tags, naming, layout, actions, hooks/transactions/policy, validation/errors, and projections.
3. Update surface docs (web, mcp, lua, cli, httpx, db, validate, policy, site API docs tab), CONTEXT glossary, README/AGENTS/scaffold docs, examples index, and CLI make reference.
4. Regenerate manpages and verify snippets/commands against the built binary, examples/widgets, and temp scaffolds.
5. Run gofmt/vet/race/arch, just docs-site, just example-site, just lint (or document golangci-lint availability), docs links/search/graph checks, then reviewer and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented user-facing documentation for the model/action layer: new docs/wiki reference pages (Model core; model HTTP+OpenAPI; model Lua/REPL; model MCP; model CLI), a Build a model-first app guide, CONTEXT glossary terms/disambiguation, README/AGENTS and scaffold templates, CLI make/overview/gen reference updates, surface-doc updates (web, mcp, lua, httpx, db, validate, policy, provider), examples/widgets/wiki README updates, site API-docs tab docs (`[api] spec`), and hand-authored manpage hex(7) model conventions. Joined pre-existing multiline wikilinks so all wikilinks resolve. Verified examples/widgets HTTP/OpenAPI/Lua flows and hex make model in a temp project. Reviewer round 1 found 3 blockers (guide provider signature, OpenAPI API notes, widgets example qualification) and round 2 found 3 blockers (multiline wikilinks, HTTP runtime cycle-claim, AGENTS rename option); all fixed and final focused verification passed all ACs with 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added model reference/guide docs, updated CONTEXT/README/AGENTS/scaffolds and surface docs, documented site API docs tab, updated CLI reference and hex(7), joined multiline wikilinks. Why: document the implemented model/action/repository architecture and project surfaces with accurate tags, naming, layout, errors, hooks/transactions, and projections, removing stale Huma/model-descriptor/resource wording. Verification: gofmt clean, go build ./..., go vet ./..., just arch, go test -race ./..., examples/widgets go test ./..., just docs-site, just example-site, just lint (fmt/lua/man/golangci-lint 0 issues), docs graph/search/link checks, generated hex.1/hex.3 clean. Risks: docs-only scope except a comment-wording update in the controller scaffold template; no runtime behavior changed.
<!-- SECTION:FINAL_SUMMARY:END -->
