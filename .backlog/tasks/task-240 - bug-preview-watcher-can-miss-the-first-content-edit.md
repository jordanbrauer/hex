---
id: TASK-240
title: 'bug: preview watcher can miss the first content edit'
status: Done
assignee: []
created_date: '2026-12-19T04:22:00Z'
updated_date: '2026-12-21T16:07:00Z'
labels:
  - bug
  - site
  - test
milestone: m-23
dependencies: []
ordinal: 240000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Full race suite intermittently fails watcher tests in two packages, although each passes repeatedly in isolation: (1) gen TestDocsCommand_serveDevTurnsWatchingOn failed after 10.55s with no 'site: rebuilt' log / stale body; (2) site/preview TestServe_watchRebuildsOnContentChange failed after 10.37s with stale body. Likely cause: preview.Serve starts the web server during boot before startWatcher's goroutine captures its initial source snapshot; a client that observes readiness and immediately edits a file can race ahead of that baseline scan, so the watcher records the edited state as initial and never rebuilds. Exposed under parallel race-suite load and potentially by TASK-239's faster pre-bound listener startup (40dcc24). Fix watcher startup so baseline capture is established before the preview reports ready/serves requests (or otherwise cannot swallow edits after readiness), and add deterministic regression cover. Keep preview Serve/listener behavior otherwise unchanged; no new deps.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A content edit made immediately after the preview answers requests is detected and rebuilt; watcher initial snapshot cannot occur after readiness and swallow the edit.
- [x] #2 Regression test deterministically covers the readiness/first-edit race; existing watch/reload, shutdown, error, and preview listener behavior remains green and no new dependencies are added.
- [x] #3 Repeat runs of gen and site/preview watcher race tests plus full race/arch/lint checks pass; one commit with clean tree.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Capture the watcher baseline synchronously before preview boot/readiness so first edits cannot be swallowed.
2. Thread the baseline into the watcher goroutine and keep reload/error behavior unchanged.
3. Run watcher tests repeatedly under race, full gates, then commit and verify.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Captured the watcher baseline synchronously before preview boot and passed it into watchFrom; startWatcher no longer races readiness/first edit. Verified repeated -race runs of site/preview watch tests and gen docs --dev watcher test; gofmt/build/vet/lint clean.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: synchronous watcher baseline before preview boot; watcher loop starts from that baseline so edits after readiness cannot be swallowed. Verification: repeated -race watcher tests in site/preview and gen, gofmt/build/vet/lint; one commit.
<!-- SECTION:FINAL_SUMMARY:END -->
