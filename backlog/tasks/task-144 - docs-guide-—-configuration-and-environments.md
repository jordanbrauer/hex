---
id: TASK-144
title: 'docs: guide — configuration and environments'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T16:59:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 144000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
How config layering works in practice: env vars, TOML/CUE, provider embedded defaults, secrets boundaries, environment taxonomy/aliases, and per-environment examples (local/test/CI/staging-like). Link to config/env/featureflag reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide covers layering order, env overrides, validation and pitfalls with verified examples.
- [x] #2 Includes a worked local/test/production example without implying staging is a canonical environment.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research config/env sources, tests, scaffold templates, and reference/guide style; confirm layering order against config.Load (set > OS env > .env.<env> > .env > UserDir > later sources > provider Configs()) (AC1)
2. Scaffold a temp project with ./hex and verify provider-default vs app-TOML override, app namespace + CUE schema, env.yaml binding, .env/.env.test/.env.production overlays, alias resolution, and a CUE validation failure; capture exact command output (AC1, AC2)
3. Write docs/wiki/content/guides/configure-environments.md with layering, namespaces/provider configs, validation, environment taxonomy, secrets boundaries, worked example and next links (AC1, AC2, AC3)
4. Cross-link the guide from reference/config.md and reference/env.md; build with just docs-site and verify /guides/configure-environments, guide index, search-index.json, graph.json, zero red wikilinks, plus man-check/lua-check unaffected (AC3)
5. Spawn a fresh reviewer subagent to re-run commands and check claims; fix findings, check ACs, and make one commit (AC4)
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/configure-environments.md and linked it from reference/config.md and reference/env.md. Layering verified against config.Load/config/schema.go/tests and reproduced in a temp scaffold built with ./hex: provider default vs app TOML (:8081, then deleting address -> :8080 from web/provider Configs()), app namespace + config/schema.cue, env.yaml binding (SERVER_ADDRESS=:9090), .env/.env.test/.env.production runs (:8080/:9091/:9092 with matching DSNs/greeting), OS env beating both files, HEX_ENV=ci -> test overlay, HEX_ENV=staging -> development fallback, and a CUE failure from DATABASE_DRIVER=mysql. Evidence: just docs-site passes and the guide renders at /guides/configure-environments/ with entries in guides/index.html, search-index.json (docs[].id) and graph.json (node + 7 outbound / 2 inbound links), 0 red wikilinks on the guide and both references; just lint (fmt-check, lua-check, man-check, golangci-lint) reports 0 issues; gofmt -l empty; go test -race ./... exit 0. Review: round 1 found one blocking claim (database.toml is generated from --db, not a published provider copy) which was fixed; round 2 verdict 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new guide docs/wiki/content/guides/configure-environments.md plus guide links in docs/wiki/content/reference/config.md and reference/env.md. Why: document how config layering actually behaves (provider Configs() defaults < later Sources < UserDir < .env < .env.<environment> < OS env < Store.Set), the namespace/provider-config roster, CUE validation failures, the development/test/production taxonomy and aliases, and secrets boundaries, with a reproducible local/test/production-style scaffold walkthrough. Verification: every command/output pasted from a temp scaffold driven by the repo-built ./hex; just docs-site, just lint, gofmt, and go test -race ./... pass; site index/search/graph include the page with no red wikilinks. Risks: docs-only, no production code touched; a dedicated deployment guide does not exist yet, so the guide links the existing Configuration, Environments, Feature flags, App in tests, hex site and publish, and install pages instead of a dead /guides/ URL.
<!-- SECTION:FINAL_SUMMARY:END -->
