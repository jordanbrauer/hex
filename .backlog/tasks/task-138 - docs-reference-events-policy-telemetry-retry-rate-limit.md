---
id: TASK-138
title: 'docs: reference — events, policy, telemetry, retry, rate limit'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T13:57:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 138000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch: events (sync/async, error reporting), policy (Casbin model/adapter, read-only Lua surface), telemetry (tracer/meter, log correlation, shutdown), retry and ratelimit. Include failure/backoff behavior and observability.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover all packages with API/config/failure semantics.
- [x] #2 Runnable or verified examples for events/policy/retry.
- [x] #3 Links to ADRs (0011,0014,0024/0026 where relevant) and guides; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Write five reference pages under docs/wiki/content/reference/: events, policy, telemetry, retry, ratelimit.
2. Verify every Go/Lua example in a scratch module (replace to this checkout) and paste real output.
3. Check each claim against package source, tests, and ADRs 0003/0011/0014/0024/0026.
4. Build the site, confirm routes, reference index, search index, graph, and zero red links; run lua-check/man-check.
5. Independent reviewer subagent verifies ACs against source; fix findings; record evidence and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built five breadth-first reference pages under docs/wiki/content/reference/: events.md (Bus, On/Emit/EmitAsync, ordering and first-error, async logging caveats, snapshot/concurrency, App wiring, emit-only Lua), policy.md (Casbin model/adapter, memory/file/FS adapters, construction, enforce and role queries, provider precedence, read-only Lua, failure/security notes), telemetry.md (Setup/Options/exporters, resource, propagation, provider config, Shutdown, ADR-0024 log correlation, no OTel logs SDK), retry.md (Do/Backoff defaults, ErrPermanent/IsRetryable, context, jitter, pitfalls), ratelimit.md (token bucket, Allow/Wait/Reserve, keyed eviction, Echo middleware, failure behavior). Removed the duplicate "retry" alias from queue/jobs.md so [[Retry]] resolves to the new page.

Every Go and Lua example ran in scratch module /tmp/hex-docs-138 (replace github.com/jordanbrauer/hex => this checkout); pasted output is real. Lua events/policy snippets verified through a real hex/lua environment.

Evidence: just docs-site (34 graph nodes, 133 links, 0 missing/red; 33 search docs; all five routes, reference-index entries, search entries and graph nodes); just lua-check; just man-check; gofmt -l . clean; go build ./...; go vet ./...; go test -race ./... all pass. No production Go changes.

Review: two independent rounds. Round 1 found three blocking findings (retry cancellation overstatement, telemetry text-vs-JSON output, ratelimit New(0,0) contradiction); round 2 found one ([[Retry]] alias collision). All fixed and verified against source/probes.

Out of scope, follow-up: telemetry/telemetry.go Options.Exporter GoDoc still says "Defaults to ExporterStdout" while the zero value is ExporterNone; the page documents the actual behavior and the source comment was left unchanged.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added five reference pages for events, policy, telemetry, retry and ratelimit, plus a one-line alias fix in queue/jobs.md so [[Retry]] resolves correctly. The pages cover purpose, mental model, API, config, failure/threading semantics, ADR links, and verified runnable examples. Verification: just docs-site (34 nodes, 133 links, 0 missing), just lua-check, just man-check, gofmt, go build, go vet, go test -race; examples compiled and run in a scratch module; two independent reviewer rounds with all blocking findings fixed. Risk: the telemetry Options.Exporter GoDoc comment is stale (zero value is ExporterNone); the docs describe actual behavior and the source fix is a follow-up. No production Go changes.
<!-- SECTION:FINAL_SUMMARY:END -->
