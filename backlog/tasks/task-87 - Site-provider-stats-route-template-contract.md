---
id: TASK-87
title: 'Site provider: /stats route + template contract'
status: To Do
assignee: []
created_date: '2026-12-06T20:05:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies: []
ordinal: 87000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
From decision-12 (accepted 2026-12-06): hex/site provider owns a /stats route emitted by both serve and build (like tags/lexicon), rendering the complete Stats: freshness distribution, expired entries with staleness, top owners/authors, wanted targets. Themes override the template; the route itself is provider-owned, not per-theme plumbing. Keep Stats() complete; no engine narrowing.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 serve and build both expose /stats with identical data; build writes stats/index.html.
- [ ] #2 Graph + link rewriting include the route; search index excludes it or marks it non-indexable (settle explicitly).
- [ ] #3 Black-box tests: route renders, empty-state data does not error, theme override works.
<!-- AC:END -->
