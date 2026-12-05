---
id: TASK-42
title: 'hex/wiki: wikilinks + callouts goldmark extenders'
status: In Progress
assignee: []
created_date: '2026-12-05T01:07:00Z'
updated_date: '2026-12-05T02:49:00Z'
labels:
  - feature
  - wiki
milestone: m-3
dependencies: []
ordinal: 42000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Per ADR-0022. Port zine/markdown's docs opinions (source: ../zine/markdown/{wikilinks,callouts}.go) as standalone goldmark.Extender implementations consumable via hex/content's Markdown.Extensions seam: [[Wikilink]] / [[Target|display]] inline parser + renderer resolving through a caller-seeded resolver (hit → <a class=wikilink>, miss → <span class=wikilink--missing> + dead-link recording), and > [!NOTE]-style callouts. Resolver indexes titles/aliases/slug-tails from []content.Page between Scan and Render (the two-phase window ADR-0019 designed for). Handler-free, content-agnostic. Tests: testdata .md fixtures, resolver hit/miss, dead-link index, display text, code-span immunity.
<!-- SECTION:DESCRIPTION:END -->
