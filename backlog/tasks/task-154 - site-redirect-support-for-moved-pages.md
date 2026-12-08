---
id: TASK-154
title: 'site: redirect support for moved pages'
status: To Do
assignee: []
created_date: '2026-12-08T01:15:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies: []
ordinal: 154000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner decision (2026-12-07): docs are not published yet and there are no users, so moved docs URLs may simply 404; legacy compatibility stubs were removed. Track redirect support as a real site-engine feature so future moves keep working.

Design/implement redirects for hex/site: decide the declaration shape (per-entry frontmatter `redirect_from`/aliases-as-routes vs site.toml `[[redirects]]`), status codes (301/308), and how serve vs static build behave. Static build should emit redirect artifacts (e.g. HTML meta-refresh/canonical pages or host-native redirect files) without indexing them as content; serve should return real redirects. Redirects must not appear in search/graph/lexicon/stats, must not shadow wikilink resolution, and must validate targets/collisions. Document the syntax and add tests for serve/build/static artifacts.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A documented redirect declaration syntax exists for moved pages (per-entry and/or site.toml), with validation for collisions/missing targets.
- [ ] #2 serve returns real redirect responses and site build emits static redirect artifacts for the same mappings.
- [ ] #3 Redirects are excluded from content indexes (search/graph/stats/lexicon/sitemap-like outputs) and do not shadow wikilinks.
- [ ] #4 Black-box tests cover serve, static build, collisions/missing targets, and a moved page example.
- [ ] #5 No new dependencies; gofmt/vet/race/lint green; docs updated.
<!-- AC:END -->
