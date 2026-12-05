---
id: TASK-76
title: 'wiki/theme: per-section page layouts'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T20:03:00Z'
labels:
  - feature
  - wiki
milestone: m-5
dependencies: []
ordinal: 76000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
THEME-ONLY FIRST (no engine change): demonstrate per-section layouts in docs/wiki's theme by branching on .Entry.Section.Name inside the template (or including section partials). Only if that degrades badly, consider a render convenience (pages/<section>.html selection) as a separate engine task — do not build template-selection machinery speculatively.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki/theme/templates/entry.html selects a per-section entry layout by branching on .Entry.Section.Name through new partials/entry-header*.html: the guides section renders a guide-style header (Guide badge + summary lead) and a numbered "In this guide" outline; every other section keeps the reference layout. No renderer/engine change.
- [x] #2 Existing entry hooks survive unchanged for the reference layout: class="infobox …", the verify verify--<state> pill classes, data-toc, the section pill and wikilinks; the existing build tests keep passing.
- [x] #3 examples/wiki/theme/templates mirrors the docs theme for the changed entry templates (entry.html and the new partials).
- [x] #4 TestExport_exampleSiteBuilds asserts the stable per-section markers on a built guides entry (data-entry-layout="guide", the Guide badge, "In this guide") and a built concepts entry (data-entry-layout="reference", "On this page"), and fails when the section branch is removed or inverted (mutation-checked).
- [x] #5 No Go engine, renderer or dependency change; npm ci && npm run build succeeds in docs/wiki and examples/wiki, and hex wiki build of both sites emits the section-specific markup (docs: reference layout; examples: guide and reference layouts).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add docs/wiki/theme/templates/partials/entry-header.html defining partials/entry-header (reference: h1 + summary, markup unchanged) and partials/entry-header-guide (Guide badge, h1, summary lead).
2. Rewire docs/wiki/theme/templates/entry.html: compute the layout from .Entry.Section.Name, tag the article with data-entry-layout, include the matching header partial, and render a numbered "In this guide" outline for guides while the reference layout keeps the existing bullet "On this page" TOC. Leave the metadata row, infobox, verify pill, content, missing pages and backlinks untouched (AC1, AC2).
3. Mirror the two changed entry templates (entry.html + the new partial) into examples/wiki/theme/templates, leaving the pre-existing brand header.html difference in place (AC3).
4. Extend TestExport_exampleSiteBuilds in cmd/hex/app/command/wiki/build/build_test.go with header/TOC-block-scoped assertions for the guides entry and the concepts entry, add TestExport_docsSiteSelectsTheReferenceEntryLayout for the docs theme, and mutation-check the section branch, the guide TOC label and the reference header (AC4).
5. Verification (AC5): npm ci && npm run build in docs/wiki and examples/wiki; just bin then hex wiki build of docs/wiki and examples/wiki, diffing a guides page against a concepts page; gofmt -l ., go build ./..., go vet ./..., go test -race ./...; lint deferred to CI.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: docs/wiki/theme/templates/partials/entry-header.html (mirrored byte-for-byte in examples/wiki, sha256 60f8795d...) defines partials/entry-header (the existing reference h1 + summary) and partials/entry-header-guide (a framed Guide header: accent badge, h1, summary lead). docs/wiki/theme/templates/entry.html now computes $layout from .Entry.Section.Name (guides -> guide, everything else -> reference), tags the article with data-entry-layout as the stable hook, includes the matching header partial, and renders a numbered "In this guide" <ol> outline for guides while the reference layout keeps the bullet "On this page" list. entry.html remains byte-identical across both themes (sha256 af9e1b7b...) as does the new partial; only the pre-existing brand header.html differs.
Decision: theme-only, no renderer/engine/dependency change — the branch reads only .Entry.Section.Name, which the renderer already passes. Exact name match on the guides section is deliberate for a demo theme; every other section (examples/wiki concepts, the docs reference root section) keeps the reference layout.
Docs reality: docs/wiki declares only the root reference section, so its entries exercise the reference branch; the guide branch lives in the mirrored example theme and is exercised by examples/wiki guides. TestExport_docsSiteSelectsTheReferenceEntryLayout pins the docs theme to the reference branch so it cannot drift from the mirror.
Tests: TestExport_exampleSiteBuilds asserts data-entry-layout plus the Guide badge and summary inside the guide header and the numbered In this guide outline on guides/getting-started, and data-entry-layout plus On this page and the bullet outline on concepts/service-provider, with cross-section negatives (no guide header on concepts, no On this page on guides). Header and TOC assertions are scoped to their blocks via a new element helper. Mutation-checked: removing the branch, inverting it, forcing guide for every entry, changing the guide TOC label, and dropping data-entry-layout from the docs theme each fail the corresponding test.
Evidence: npm ci && npm run build clean in docs/wiki and examples/wiki (Tailwind picks up every new utility: bg-accent, text-accent-text, uppercase, tracking-wide, list-decimal, py-4, ...); just bin plus hex wiki build of both sites emits data-entry-layout="guide" with the Guide header and In this guide on guides/getting-started, data-entry-layout="reference" with On this page on concepts/service-provider and /repl/; reference pages keep class="infobox ...", verify verify--expired, data-toc, the section pill and wikilinks (the reference markup diff is only the added data attribute plus whitespace).
Gates: gofmt clean, go build ./..., go vet ./..., go test -race ./... (83 packages, 0 failures). golangci-lint is not installed locally and man-check is CI-owned; go run ./cmd/hex gen-man produced no manpage diff.
Review: one independent subagent round, 5/5 ACs pass, 0 blocking findings; its nit to assert the concepts entry has no guide header was applied and mutation-verified, and its plan-wording nits were fixed.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: both wiki themes now select an entry layout from .Entry.Section.Name (new partials/entry-header.html); guides render a framed Guide header and a numbered In this guide outline, every other section keeps the reference header and On this page list. data-entry-layout is the stable hook, mirrored in examples/wiki and documented there.
Why: m-5 docs-site polish — per-section layouts proven theme-only, with no engine, renderer or dependency change.
Verification: gofmt clean, go build, go vet, go test -race ./... (83 packages, 0 failures); TestExport_exampleSiteBuilds covers the guide and reference layouts (mutation-checked) and TestExport_docsSiteSelectsTheReferenceEntryLayout covers the docs theme; npm ci && npm run build clean in both frontends; hex wiki build of docs/wiki and examples/wiki inspected against a HEAD-theme baseline (only entry headers/TOC and data-entry-layout differ).
Risks: the layout branch keys on the literal section name guides, which is intended for the demo themes; docs/wiki only has the reference section, so its guide branch is exercised through the mirrored example theme rather than the docs content.
<!-- SECTION:FINAL_SUMMARY:END -->
