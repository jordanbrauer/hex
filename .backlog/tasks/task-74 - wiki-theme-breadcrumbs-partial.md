---
id: TASK-74
title: 'wiki/theme: breadcrumbs partial'
status: Done
assignee: []
created_date: '2026-12-05T19:19:00Z'
updated_date: '2026-12-05T19:52:00Z'
labels:
  - feature
  - wiki
milestone: m-5
dependencies: []
ordinal: 74000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
SITE-LEVEL ONLY (no Go, no engine change): a Home › Section › Page partial in docs/wiki/theme/templates/partials (mirrored in examples/wiki), derived from .Entry.Section and the slug, included from page templates. Renderer/theme tests cover the markup, not new engine data.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 docs/wiki/theme/templates/partials/breadcrumbs.html defines a Home › Section › Page trail built only from existing view data (.Entry.Section, .Entry.Title) — no renderer fields added.
- [x] #2 entry.html includes the trail partial; section.html and tag.html include trails derived from .Section and .Tag (the view data the renderer already passes).
- [x] #3 examples/wiki/theme/templates mirrors the docs theme: the breadcrumbs partial is identical, and the example theme's entry/section/tag templates include it.
- [x] #4 TestExport_exampleSiteBuilds asserts the trail markup on the built entry page (Home › Guides › Getting Started) and on the built section, tag, and root-section pages.
- [x] #5 No Go engine changes; both site frontends build (npm ci && npm run build in docs/wiki and examples/wiki).
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add docs/wiki/theme/templates/partials/breadcrumbs.html with three defines: partials/breadcrumbs (entry: Home › Section › Page from .Entry.Section/.Entry.Title), partials/breadcrumbs-section (Home › Section.Title), partials/breadcrumbs-tag (Home › Tags › Tag.Display). Tailwind utilities only; skip the section crumb when the section is the root fallback (Prefix "/") since that page is Home itself.
2. Include the trail from docs theme entry.html, section.html, tag.html.
3. Mirror all four files into examples/wiki/theme/templates (breadcrumbs partial byte-identical).
4. Extend TestExport_exampleSiteBuilds in cmd/hex/app/command/wiki/build/build_test.go: assert aria-label="Breadcrumb" + Home › Guides › Getting Started on the entry page, Home › Guides on the section page, Home › Tags › guides on a tag page, and Home › Welcome (no redundant root section crumb) on the root-level page.
5. Verify: gofmt -l ., go build ./..., go vet ./..., go test -race ./...; npm ci && npm run build in docs/wiki and examples/wiki; hex wiki build both sites and inspect the emitted HTML.

3a. Refinement after self-verify: a root fallback section (Prefix "/") has no section page of its own, so instead of dropping the crumb the trail names the section as plain text (Home › Reference › Page); sections with a real prefix link to it. Tests and notes updated accordingly.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: docs/wiki/theme/templates/partials/breadcrumbs.html (mirrored byte-for-byte in examples/wiki/theme/templates/partials/breadcrumbs.html, sha256 c8cbc8e5…). It carries three defines built only from view data the renderer already passes: `partials/breadcrumbs` (entry: Home › Section › Page from .Entry.Section + .Entry.Title, or Home › Page when the entry has no section), `partials/breadcrumbs-section` (Home › Section.Title for .SectionPageView), `partials/breadcrumbs-tag` (Home › Tags › Tag.Display for .TagPageView). Tailwind utilities only (mb-4 text-sm text-muted, m-0 flex flex-wrap items-center gap-2 p-0, text-text current crumb, aria-hidden separators); no component CSS added.
Included from entry.html, section.html and tag.html in both themes; those three templates remain byte-identical across docs/wiki and examples/wiki (only the pre-existing brand header.html/theme.toml differ).
Decision: a root fallback section (Prefix "/" — docs/wiki's only section, and examples/wiki's Reference) has no section page of its own (cmd.go skips it; index.html is that page), so the crumb names the section as plain `<li class="text-muted">` instead of linking to Home twice. Sections with a real Prefix link to .Prefix.
Tests: cmd/hex/app/command/wiki/build/build_test.go, TestExport_exampleSiteBuilds — a new `breadcrumb` helper extracts the `<nav aria-label="Breadcrumb">` block so header-nav links cannot satisfy assertions. Covers Home › Guides › Getting Started on an entry (2 separators, current crumb aria-current), Home › Guides on the section page, Home › Tags › guides on the tag page, and Home › Reference (plain) › Welcome on a root-section entry. Mutation-checked: removing any include or making the section crumb non-linked fails the test (build_test.go:305) — verified by temporary local edits, restored (sha256 re-checked).
Evidence: `just bin` + `./hex wiki build` for docs/wiki (→ /tmp/wiki-docs-bc) and examples/wiki (→ /tmp/wiki-example-bc) emit the trails above; `npm ci && npm run build` clean in docs/wiki and examples/wiki, and both built public/css/app.css bundles contain the new utility classes. No Go engine/renderer change; no dependency change. Engine fixture themes (cmd/hex/app/command/wiki/testdata/theme, wiki/provider/testdata/theme) deliberately untouched — they are minimal engine fixtures, not the demo sites.
Gates: gofmt clean, go build ./..., go vet ./..., go test -race ./... (83 packages, 0 failures), npm builds. golangci-lint/man-check not installed locally — lint is deferred to CI.
Review: one fresh independent subagent round, 5/5 ACs pass, 0 blocking findings; its nudge to scope the test assertions to the breadcrumb nav was applied and mutation-verified.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added a breadcrumbs partial (entry, section, and tag trails) to both wiki themes and wired it into entry.html, section.html, and tag.html; extended the example-site build test to assert the trails.
Why: milestone m-5 docs-site polish — readers get a Home › Section › Page trail on the built/served sites, site-level only (no Go, no engine data, no new deps).
Verification: gofmt clean, go build, go vet, go test -race ./... (83 packages, 0 failures); TestExport_exampleSiteBuilds asserts the entry/section/tag/root trails and fails when an include or the section link is removed; hex wiki build of docs/wiki and examples/wiki emits the expected markup; npm ci + npm run build clean in both frontends.
Risks: root fallback sections (Prefix "/") render the crumb as plain text because index.html is their page — intentional, documented in the partial; the entry page now shows the section both as a crumb and as the pre-existing metadata pill (cosmetic, left as-is).
<!-- SECTION:FINAL_SUMMARY:END -->
