---
id: TASK-72
title: 'wiki/theme: random-entry shuffle button'
status: To Do
assignee: []
created_date: '2026-12-05T19:19:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 72000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Port ../wiki's random-entry.ts: any anchor with data-random-entry fetches /search-index.json (already emitted) and navigates to a randomly picked page URL, silently no-oping on failure. Ship it as a small widget module in docs/wiki/resources/js (and examples/wiki), with a header/footer affordance in the theme. Client-side feature only — engine untouched.
<!-- SECTION:DESCRIPTION:END -->
