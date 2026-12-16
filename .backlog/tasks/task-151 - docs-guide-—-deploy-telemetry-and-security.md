---
id: TASK-151
title: 'docs: guide — deploy, telemetry and security'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T19:04:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 151000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path to production: build/release (GoReleaser/manpages), config/secrets, logging/telemetry (OTel setup + log correlation), health/shutdown, security posture (Lua plugins trusted, admin surfaces), and observability checklist. Link to operations/reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide covers a deployable configuration with verified build/config examples.
- [x] #2 Explains telemetry shutdown, health checks and security boundaries honestly.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify build/version, scaffold config, health/shutdown, telemetry and security commands against the current tree.
2. Write docs/wiki/content/guides/deploy-observe-secure.md with verified snippets, expected output, pitfalls, checklist and next links.
3. Add reciprocal links from Telemetry, Logging, Policy and the testing guide.
4. Run just docs-site and assert the guide appears in the index, search, graph and has no red wikilinks; run lua-check/man-check.
5. Independent reviewer verifies ACs, then one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/deploy-observe-secure.md: identified builds and ldflags, scaffolded GoReleaser/release artifacts, embedded config + env.yaml bindings + secrets boundary, health/readiness and the explicit-shutdown trap (os.Exit skips deferred kernel.Shutdown; provider reverse-order flush), telemetry stdout/OTLP, service resource, tracer/meter use, flush, trace-correlated slog records and their limits, a verified local runnable check, HTTP security headers/compression/rate-limit/policy boundaries, Lua plugin/REPL trust model, pitfalls and production checklist. Added reciprocal links from Telemetry, Logging, Policy, Rate limiting and the testing guide. Also corrected the pre-existing wrong c.RealIP()/forwarded-header claim in reference/ratelimit.md, which the guide would otherwise have duplicated. Verification: just docs-site green; page at /guides/deploy-observe-secure; present in guides/index.html, search-index.json and graph.json; 34 wikilinks, 0 unresolved; just lua-check and just man-check clean; gofmt/build/vet/test-race pass. Reviews: round 1 found env.yaml/RealIP errors and round 2 found the scaffold os.Exit shutdown trap; all fixed and the shutdown fix was independently re-verified against the template, registry and a live scaffold. Out of scope, not fixed: web/provider/serve.go's Long help still says the serve command hands off to deferred shutdown, which is the same trap; needs a production-code follow-up.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added the deploy/telemetry/security guide, reciprocal reference links, and a rate-limit reference accuracy fix. Why: give a worked path from build to production with verified commands and honest security/telemetry limits. Verification: just docs-site (index/search/graph, zero unresolved wikilinks), just lua-check, just man-check, gofmt, go build, go vet, go test -race. Risks: docs-only; web/provider/serve.go help text still describes the old deferred-shutdown behavior and should get a follow-up production fix.
<!-- SECTION:FINAL_SUMMARY:END -->
