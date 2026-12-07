---
id: TASK-51
title: Archive the zine repo and remove its obsolete engine docs
status: To Do
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-07T16:07:00Z'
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
Maintainer action (decision-8 retired Track 3, so the old "shrink wiki/plan to Track 3" wording is dead): archive the GitHub repo `jordanbrauer/zine` (`gh repo archive jordanbrauer/zine`) and delete the obsolete engine docs left there (engine.md, provider-boot.md, theme.md, docs/hex-module.md). The in-repo portion is already done (doc-5/doc-6 banners, doc-1, README, AGENTS). Acceptance: repo archived, stale zine docs removed, and no hex file points at ../zine.
<!-- SECTION:DESCRIPTION:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified 2026-12-07: repo jordanbrauer/zine is archived (isArchived true); root engine.md, provider-boot.md and theme.md are gone; no hex file references ../zine. Remaining acceptance item: docs/hex-module.md is still present. Finishing it needs unarchive -> delete -> rearchive, since archived repos are read-only. Owner action.
<!-- SECTION:NOTES:END -->
