---
id: TASK-269.1
title: >-
  contracts: add shared conformance suites for cache, disk, queue, session, and
  policy drivers
status: Done
assignee: []
created_date: '2026-12-22T02:51:00Z'
updated_date: '2026-12-22T21:20:00Z'
labels: []
milestone: m-25
dependencies: []
references:
  - cache
  - disk
  - queue
  - session
  - policy
documentation:
  - doc-18
parent_task_id: TASK-269
priority: medium
type: feature
ordinal: 284000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Create shared driver conformance suites for existing cache, disk, queue, session, and policy interfaces and run them against embedded drivers so future external drivers are cheap to validate.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Each named seam has a documented shared contract suite exercised by its embedded/in-process drivers.
- [x] #2 Contract tests cover core semantics, error cases, and cleanup; just check passes and driver author docs explain how to run the suite.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added cachetest/disktest/queuetest/sessiontest/policytest shared suites, wired all embedded drivers to run them, documented driver-author usage, updated doc-18 matrix.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: shared conformance suite packages per seam, driver test wiring, reference/testing docs, doc-18 matrix. Why: TASK-269.1 driver contracts. Verification: gofmt clean, go build, go vet, go test -race, just check, just arch, git diff --check. Risks/follow-ups: contracts use real-time TTL/delay waits; disk test configures private/public modes due defaults; minor queue subtest naming/goroutine mustID hygiene.
<!-- SECTION:FINAL_SUMMARY:END -->
