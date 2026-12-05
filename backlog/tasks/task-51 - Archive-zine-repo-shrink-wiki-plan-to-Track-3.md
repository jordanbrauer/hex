---
id: TASK-51
title: Archive zine repo, shrink wiki/plan to Track 3
status: To Do
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:59:00Z'
labels:
  - chore
  - wiki
milestone: m-3
dependencies:
  - TASK-43
ordinal: 51000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Once the port lands: archive ../zine (used nowhere else per decision-7), update wiki/plan to Track-3-only (consumer app), remove obsolete zine/docs/hex-module.md, and mark doc-5/doc-6 here as fully historical. Depends on TASK-43 (core landed) at minimum; do last.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
In-repo portion done: doc-5 marked landed, doc-1 scope table updated (hex/wiki landed), README package matrix + dogfood note, AGENTS.md layout. REMAINING (needs maintainer): archive the ../zine GitHub repo (gh repo archive jordanbrauer/zine) — external, irreversible action, not taken here; and trim wiki/plan/ to Track 3 only in that repo.
<!-- SECTION:NOTES:END -->
