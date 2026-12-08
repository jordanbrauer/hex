---
id: TASK-146
title: 'docs: guide — events and queues'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T17:38:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 146000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for async work: define events, subscribers, Emit/EmitAsync error behavior, queue publish/consume, jobs runner retries/backoff/DLQ, bounded concurrency, and testing. Link to events/queue reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide has runnable/verified examples for an event and a queued job, including retry/failure behavior.
- [x] #2 Explains lifecycle/shutdown and testing strategy.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Verify every program and test against a temp module with a replace directive (events, EmitAsync, queue, SQLite, jobs, provider lifecycle, tests).
2. Write docs/wiki/content/guides/events-and-queues.md: events/subscribers and Emit vs EmitAsync, queue publish/consume with memory and SQLite, jobs Runner retries/backoff/DLQ, provider lifecycle and bounded concurrency, deterministic testing, pitfalls, next links.
3. Build the site with just docs-site; verify /guides/events-and-queues, guide index, search index, graph and zero red wikilinks; run lua-check and man-check.
4. Run gofmt/go build/go vet/go test -race, then independent reviewer, fix findings, commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/events-and-queues.md (1461 lines) as the worked path for async work.

Verified in a scratch module (`replace github.com/jordanbrauer/hex => /Users/jorb/Code/github.com/jordanbrauer/hex`):
- events/main.go: Emit dispatch order, first-error return, unsubscribe idempotent, Size.
- async/main.go: EmitAsync logs through hex/log at Info; bare log.Init() drops it.
- queue/main.go: memory backend publish-before-subscribe, delayed delivery, error redelivery (attempt 2).
- sqlite/main.go: message survives queue close/reopen (durable delivery).
- jobs/main.go: retry after backoff, unknown-name DLQ, MaxAttempts exhaustion DLQ (attempt 3).
- provider/main.go: queue provider + lazy jobs provider; Register/Boot/Shutdown; Bootstrap and Shutdown run cleanly.
- lifecycle/main.go: two runners give peak 2 concurrent jobs; Stop waits for the in-flight job (>=150ms).
- checkout/checkout.go + checkout_test.go: 5 black-box tests pass with -race (events order/first error/unsubscribe, event+job service, retry count, dead-letter envelope).
Also verified the setup block from a clean module (post-paste `go mod tidy`), the `sqliteQueue` fragment, and the provider Register fragment.

Build/link evidence: `just docs-site` green; /guides/events-and-queues renders, appears in guides/index.html, search-index.json and graph.json; 0 red links; backlinks from reference/events, reference/queue, reference/queue/jobs. `just lua-check`, `just man-check`, gofmt, go build, go vet, go test -race all pass.
Review: independent subagent round 1 found 2 blocking docs runnability issues (tidy-before-package, missing modernc driver note); both fixed. Round 2 verdict: 4/4 ACs PASS, 0 blocking findings, ready to commit.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added a task-oriented guide at docs/wiki/content/guides/events-and-queues.md covering events and subscribers, Emit vs EmitAsync and log visibility, memory and SQLite queue publish/consume, the jobs Runner with retries/backoff/DLQ, provider lifecycle with bounded concurrency and drain, deterministic black-box tests, pitfalls, and next links. Every program, fragment and test was run against the current tree; all expected outputs are captured. Linked the guide from the events, queue and queue/jobs reference pages. Verification: just docs-site (guide page, index, search, graph, 0 red links), just lua-check, just man-check, gofmt, go build ./..., go vet ./..., go test -race ./... all pass; independent reviewer 4/4 ACs PASS, 0 blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
