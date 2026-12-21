---
id: TASK-240
title: 'bug: preview watcher can miss the first content edit'
status: To Do
assignee: []
created_date: '2026-12-19T04:22:00Z'
updated_date: '2026-12-21T16:05:00Z'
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
- [ ] #1 A content edit made immediately after the preview answers requests is detected and rebuilt; watcher initial snapshot cannot occur after readiness and swallow the edit.
- [ ] #2 Regression test deterministically covers the readiness/first-edit race; existing watch/reload, shutdown, error, and preview listener behavior remains green and no new dependencies are added.
- [ ] #3 Repeat runs of gen and site/preview watcher race tests plus full race/arch/lint checks pass; one commit with clean tree.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Confirm watcher startup ordering vs web server readiness in site/preview; add deterministic failing regression that edits immediately after readiness. 2. Establish baseline before serving/readiness without blocking preview boot; preserve watch/reload behavior and error handling. 3. Verify gen docs --serve --dev/watch and site/preview watcher tests under -race repeatedly and full suite; record evidence.
<!-- SECTION:PLAN:END -->
