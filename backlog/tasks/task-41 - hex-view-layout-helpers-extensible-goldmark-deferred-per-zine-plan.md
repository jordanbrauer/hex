---
id: TASK-41
title: 'hex/view: layout helpers + extensible goldmark (deferred per zine plan)'
status: To Do
assignee: []
created_date: '2026-12-04T22:43:00Z'
labels:
  - icebox
  - view
milestone: m-1
dependencies: []
ordinal: 41000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wiki plan 'smaller deltas', deferred in DECISIONS.md (not P0 — the zine engine ships its own Theme on stdlib html/template and does not use hex/view). Two small items when revived: (1) block/slot-style layout composition helpers so page templates don't hand-roll layout wiring; (2) surface goldmark extension registration on view/md's preprocessor (Options exist via viewmd.New(goldmark.Markdown); just needs exposing).
<!-- SECTION:DESCRIPTION:END -->
