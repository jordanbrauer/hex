---
id: TASK-267.2
title: 'testing: add fakes and assertions for queue, events, cache, and disk'
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T20:44:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - hextest
  - queue
  - events
  - cache
  - disk
documentation:
  - doc-18
parent_task_id: TASK-267
priority: medium
type: feature
ordinal: 281000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Provide test fakes/assertion helpers for existing queue, events, cache, and disk seams where behavior cannot be asserted through current helpers.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Typical action and service tests can assert emitted events, queued jobs, cache state, and disk/filesystem effects through documented helpers.
- [x] #2 Black-box tests cover each fake/assertion helper; docs and reference pages updated.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add EventRecorder, RecordingQueue, RecordingCache, TempDisk helpers in hextest with nil-safe, thread-safe APIs and t.Cleanup cleanup.
2. Add black-box tests covering recording, assertions, cleanup, concurrency, and failure messages for each helper.
3. Update hextest package docs, reference/events, reference/queue, reference/cache, reference/disk, reference/hextest, and testing/events-queues/cache-disk guides.
4. Verify with gofmt, build, vet, race, just check, git diff --check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added hextest EventRecorder, RecordingQueue, RecordingCache, and TempDisk helpers with black-box tests, package docs, and reference/guide updates; fixed two docs wording issues found in review.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: hextest events/queue/cache/disk test helpers and assertions, black-box tests, docs. Why: TASK-267.2 testing completion. Verification: gofmt clean, go build, go vet, go test -race, just check, git diff --check. Risks/follow-ups: RecordingQueue records publishes without delivery; cache backend-error assertion branches lack direct test coverage.
<!-- SECTION:FINAL_SUMMARY:END -->
