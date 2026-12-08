---
id: TASK-131
title: 'docs: information architecture, sections and guide UX'
status: To Do
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:12:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies: []
ordinal: 131000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Foundation for the docs/wiki rebuild. Replace the single flat `reference` section with the user-facing IA: start, guides, concepts, reference, operations. Use the local `../wiki` project as the UX reference (flat guide index, guide page with TOC right rail, backlinks, aliases, breadcrumbs) but write hex content fresh. Produces `docs/wiki/content/site.toml` sections/nav, the landing/start page structure, section index templates/layouts if the theme needs them (per-section layouts already exist), a docs style guide (frontmatter fields, summary/aliases/tags, voice, code-block conventions, GoDoc/ADR links, snippet verification expectations), and URL aliases for moved pages so existing links keep working. No component content yet beyond placeholders; no README/manpage link changes (hosting comes later).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 site.toml declares start/guides/concepts/reference/operations sections and the rendered nav/landing reflects them.
- [ ] #2 Guide UX follows the ../wiki pattern: flat guide index, guide page with TOC/backlinks/breadcrumbs, aliases; document any deliberate differences.
- [ ] #3 A docs style guide page exists and is linked from the contributing/docs section (frontmatter, voice, snippets, links, review expectations).
- [ ] #4 Existing URLs for welcome/repl/release/hooks/lua-bindings keep working or have explicit aliases/redirects.
- [ ] #5 just docs-site builds and the new section pages render; lua-check/man-check unaffected.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Rendering note (2026-12-07): guide/reference pages use ordinary fenced code blocks (chroma highlights lua/teal/go). No custom `:::lua-api` block in the first pass; static pages now, generated reference via decision-22 later, Go block only if live embedding becomes necessary.
<!-- SECTION:NOTES:END -->
