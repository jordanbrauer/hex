---
id: TASK-41
title: 'hex/view: layout helpers + extensible goldmark (deferred per zine plan)'
status: To Do
assignee: []
created_date: '2026-12-04T22:43:00Z'
updated_date: '2026-12-22T02:59:00Z'
labels:
  - icebox
  - view
milestone: m-24
dependencies: []
references:
  - .backlog/docs/zine/doc-6 - Zine-Engine-Decisions.md
ordinal: 41000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Wiki-era 'smaller deltas' deferred in .backlog/docs/zine/doc-6 (zine engine retired per decision-11; hex/site supersedes). One item remains: block/slot-style layout composition helpers so page templates don't hand-roll layout wiring. Item 2 (goldmark extension registration) shipped: view/md.New(goldmark.Markdown) is exported.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Block/slot layout composition helpers in hex/view so page templates avoid hand-rolled layout wiring, with tests and a docs example.
- [ ] #2 reference/view docs updated; item 2 (view/md.New) left as shipped, no code change.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Groom 2026-12-21: replaced missing DECISIONS.md ref with doc-6; struck shipped item 2; added ACs.

Scope default locked with doc-18 parity setup: out of parity, moved to icebox.
<!-- SECTION:NOTES:END -->
