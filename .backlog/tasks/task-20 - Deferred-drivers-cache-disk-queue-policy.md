---
id: TASK-20
title: 'Deferred drivers: cache/disk/queue/policy'
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - feature
  - icebox
milestone: m-1
dependencies: []
references:
  - .backlog/docs/doc-1 - Hex-Framework-Plan.md
ordinal: 20000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Drivers deferred by ADRs/PLAN: cache redis+memcached, disk s3/minio/gcs, queue sqs/rabbitmq/kafka. Pick off individually as consumer apps demand. (policy SQL adapter shipped in policy/sql via TASK-233 — removed from deferred list.)
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-06: umbrella for deferred drivers — labelled icebox; write per-driver ACs when a consumer demands one.

Groom 2026-12-21: dropped 'policy SQL adapter' (shipped policy/sql, TASK-233).
<!-- SECTION:NOTES:END -->
