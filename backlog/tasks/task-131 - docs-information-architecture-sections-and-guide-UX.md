---
id: TASK-131
title: 'docs: information architecture, sections and guide UX'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:25:00Z'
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
- [x] #1 site.toml declares start/guides/concepts/reference/operations sections and the rendered nav/landing reflects them.
- [x] #2 Guide UX follows the ../wiki pattern: flat guide index, guide page with TOC/backlinks/breadcrumbs, aliases; document any deliberate differences.
- [x] #3 A docs style guide page exists and is linked from the contributing/docs section (frontmatter, voice, snippets, links, review expectations).
- [x] #4 Existing URLs for welcome/repl/release/hooks/lua-bindings keep working or have explicit aliases/redirects.
- [x] #5 just docs-site builds and the new section pages render; lua-check/man-check unaffected.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Declare start/guides/concepts/reference/operations in docs/wiki/content/site.toml (ordered, prefixed) and keep the five existing root pages reachable at their current slugs until TASK-133 migrates them.
2. Rework the docs theme: landing lists every section with one-line intros and an empty state; section index renders the flat guide list (title/summary/read time) with an empty state; reuse the existing per-section entry layouts (guide header, numbered TOC, breadcrumbs, backlinks) unchanged.
3. Add the docs style guide as a site page (frontmatter, aliases/tags, draft/visibility, voice, code fences, GoDoc/ADR citations, snippet verification, link + guide-UX conventions) and link it from docs/wiki/README.md and CONTRIBUTING.md.
4. Verify: just docs-site (frontend + ./hex site build), assert nav/sections/legacy routes/search/graph, run go test -race ./..., just lua-check, just man-check.
5. Independent reviewer subagent over the diff; fix findings; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Rendering note (2026-12-07): guide/reference pages use ordinary fenced code blocks (chroma highlights lua/teal/go). No custom `:::lua-api` block in the first pass; static pages now, generated reference via decision-22 later, Go block only if live embedding becomes necessary.

Built: site.toml now declares start/guides/concepts/reference/operations in reading order (reference moved from / to /reference/). Landing renders one card per section with a one-line intro and a coming-soon empty state; section indexes render the same flat list (guides add read time) with an empty state. Guide pages keep the existing framed guide header, numbered "In this guide" outline, tags/read time, breadcrumbs, backlinks and alias resolution; the outline now skips the page-level h1 and hides when a guide has no steps, so the first step is 1. The docs style guide lives at content/reference/style-guide.md (/reference/style-guide) and is linked from docs/wiki/README.md and CONTRIBUTING.md. examples/wiki/theme/templates/entry.html was updated byte-identically to keep the coupled theme copies aligned.

Decisions: no root-fallback section is declared. The five legacy pages keep their current root URLs (no dead routes) but are unlisted in section indexes until TASK-133; a root fallback would duplicate the home nav link and create a section that disappears next ticket. This is documented in README + style guide. Aliases resolve wikilinks/search only and emit no redirect routes, so TASK-133 must keep old-slug stubs or a redirect mechanism must land for "old slugs still resolve".

Engine gaps recorded (not implemented): site.Section has no description/title-blurb field, so per-section intro copy lives in theme/templates/partials/section-intro.html; the engine TOC includes the h1, which the theme now filters for guides; search/graph contain entries only, not the generated section index routes. chroma has no Teal lexer (lexers.Get("teal") == nil), so teal fences render unhighlighted — the style guide says so instead of repeating the ticket note's claim.

Evidence: `just docs-site` → "dist/wiki built and verified" (Vite frontend + ./hex site build + assert-site). dist/wiki/{welcome,repl,release,hooks,lua-bindings}/index.html all exist and are non-empty; dist/wiki/{start,guides,concepts,reference,operations}/index.html exist; landing has data-section="start|guides|concepts|reference|operations" in order and the header nav links all five prefixes; search-index.json and graph.json include /reference/style-guide plus the five legacy pages. Scratch builds (copy of content+theme) proved the guide index is a flat title/summary/read-time list, guide pages render data-entry-layout="guide", entry-header--guide, a numbered In this guide <ol> starting at the first h2, Home › Guides › title breadcrumbs and a Linked from block; a title-only guide renders no TOC box. Gates: gofmt -l . empty, go vet ./..., go test -race ./... (0 FAIL), just lua-check, just man-check, GOTOOLCHAIN=go1.26.11 just lint → golangci-lint 0 issues, just example-site → built and verified.

Review: round 1 subagent found 2 blocking doc/UX issues (guide double numbering; false summary/backcrumb claims) — both fixed. Round 2 subagent verdict PASS, 5/5 ACs, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: docs/wiki/content/site.toml declares the five-section IA (start, guides, concepts, reference, operations); the docs theme gets an IA landing (section cards, one-line intros, coming-soon states), a shared section-intro partial, a flat section/guide index with read times and an empty state, and a guide outline that skips the page h1 and hides when empty; a new reference/style-guide page documents frontmatter, voice, code fences, callouts, citations, snippet verification, guide UX and review expectations; README/CONTRIBUTING link it; the docs-site test comment now matches the new IA. Why: the docs rebuild needs a real IA and one authoring contract before content tickets land, and the old single root "reference" section left landing/nav with nothing to link to.

Verification: just docs-site (frontend + ./hex site build + artifact assertions), all five section routes and all five legacy routes non-empty, search/graph carry the new style-guide page, scratch guide builds proved the guide index/header/TOC/breadcrumbs/backlinks behaviour, gofmt/vet/go test -race/lua-check/man-check/lint (GOTOOLCHAIN=go1.26.11, 0 issues)/example-site all clean. Independent reviewer verdict PASS 5/5 ACs, 0 blocking findings.

Risks: the five legacy pages are temporarily unlisted from the landing until TASK-133 moves them (URLs stay live); aliases are not redirects, so TASK-133 needs old-slug stubs or a redirect feature; section intro copy lives in the theme because site.Section has no description field.
<!-- SECTION:FINAL_SUMMARY:END -->
