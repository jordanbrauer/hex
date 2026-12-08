---
id: TASK-147
title: 'docs: guide — cache and disk'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T17:56:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 147000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Worked path for state and files: cache get/set/TTL/delete and eviction semantics; disk drivers, mounts, DSNs (`<driver>://<mount>/<path>`), local vs S3/MinIO through the same interface, Lua handles, and testing with temp roots. Link to cache/disk reference.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Guide covers cache and disk end-to-end with verified local examples and the DSN/mount model.
- [x] #2 Explains default disk vs named mounts and the Disk interface boundary.
- [x] #3 Links/style/build/search correct.
- [x] #4 Independent reviewer verifies claims.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Research cache/disk packages, providers, Lua bindings, configs, existing guide conventions.
2. Run every example in a scratch module with a replace directive; capture real output.
3. Verify the scaffold wiring (hex init --cache plus a hand-added disk provider) and a Lua disk.mount transcript.
4. Write docs/wiki/content/guides/cache-and-disk.md and link it from the Cache and Disk reference pages.
5. Run just docs-site, check the guide in the index/search/graph with zero red wikilinks, and confirm just lua-check/man-check are unaffected.
6. Spawn a fresh reviewer subagent, fix findings, and make one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built docs/wiki/content/guides/cache-and-disk.md (14 sections): cache provider wiring/config, get/set/TTL/delete/has/increment with miss-vs-error semantics, lazy expiry and concurrency, disk provider wiring (default, [disks.*], local roots, merged embedded defaults), the Disk interface and path rules, named mounts and <driver>://<mount>/<path> DSNs, the Backend hook for S3/MinIO with capability limits, a cache-aside worked example, Lua cache/disk and disk.mount handles, deterministic black-box tests, pitfalls, and next links. Linked from reference/cache.md and reference/disk.md.

Evidence: all six Go programs, the filecache tests, and the Lua transcript ran in /tmp/hexdoc147/scratch (module example.com/storagedemo with replace to the checkout) and /tmp/hexdoc147/demo (hex init --cache plus a hand-added disk provider); the pasted outputs are those runs. just docs-site: guide at /guides/cache-and-disk, in the guides index, search-index, and graph (inbound from both reference pages), zero dangling wikilinks. just lint (fmt-check + lua-check + man-check + golangci-lint, 0 issues), go build, go vet, go test -race all pass.

Review: round 1 found two blocking accuracy findings - Clear mislabelled as outside the Cache interface, and the embedded disk defaults merge (default = "local" plus [disks.local]) with app config, which changes the default-vs-mount rules. Both fixed and reproduced with probes. Round 2: 4/4 ACs pass, approve after one sentence fix about when the no-default error occurs; applied. Also renamed the example package store -> filecache because CONTEXT.md avoids "Store", and re-ran the tests.

Known follow-up (out of scope, pre-existing): reference/disk.md lines ~209-215, ~225 and ~269 still state the no-disk-config errors and "several disks, no default" without the embedded-defaults merge qualifier; the guide's verified behaviour contradicts them. Left for docs QA/grooming.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added a task-oriented cache-and-disk guide with verified Go, Lua and test examples, and linked it from the Cache and Disk reference pages. Why: the guides section had no worked path for derived state (cache) or files (disk), and the default-vs-mount/Backend model was only reference-shaped. Verification: just docs-site (guide in index/search/graph, zero dangling links), just lint (golangci-lint 0 issues), gofmt/build/vet/test-race; every example re-ran in a scratch module and a temp scaffold. Risks: docs only, no production changes; a pre-existing stale embedded-defaults passage in reference/disk.md is recorded as a follow-up.
<!-- SECTION:FINAL_SUMMARY:END -->
