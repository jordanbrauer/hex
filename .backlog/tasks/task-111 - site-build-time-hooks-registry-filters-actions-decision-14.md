---
id: TASK-111
title: 'site: build-time hooks registry (filters/actions, decision-14)'
status: Done
assignee: []
created_date: '2026-12-07T01:19:00Z'
updated_date: '2026-12-07T16:38:00Z'
labels:
  - site
  - feature
milestone: m-3
dependencies: []
ordinal: 111000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Decision-14 is accepted with all open items settled, but its implementation is untracked. Build the Go side first, without the Lua bridge: site/hooks package with one priority-ordered registry of filters (value + context -> value) and actions (context), dot-namespaced names, integer priorities default 10, stable registration-order tie-break, registry frozen after Boot. Wire invocation points into site.Build per the catalogue (entry.include, entry.frontmatter, markdown.source, markdown.html, page.toc, page.plaintext, entry.finalized, site.entries, search.document; build.before/after, page.rendered, serve.started/site.reloaded), with the empty-registry fast path, strict content filters vs tolerant actions, and independent HTML vs TOC/plaintext. Provider binds the registry as "site.hooks" for app providers to add Go filters before Boot. Read decision-14 for the catalogue, context shapes and semantics.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 site/hooks exists with the priority registry, typed contexts, freeze-after-Boot and empty-registry fast path, with black-box tests (ordering, tie-break, failure policy).
- [x] #2 site.Build (serve + build paths) invokes every v1 hook at its documented point; HTML vs TOC/plaintext independence is tested.
- [x] #3 Strict vs tolerant failure policy is implemented and tested; no hook can silently corrupt output.
- [x] #4 Provider binds site.hooks; Go filter registered in a fixture is observable in a build; docs contract page stubs out (full docs can land with the Lua bridge).
- [x] #5 No Lua work in this ticket; gofmt/vet/race green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add site/hooks: typed contexts/values, validation against the v1 catalogue, priority + registration-order registry, freeze, empty fast path, strict filters / tolerant actions, black-box tests.
2. Add content.Loader.BodyTransform so markdown.source can rewrite a body before goldmark; unit-test it in content.
3. Wire every catalogue hook into site.Build (Options.Hooks) with conversions; tests for a Go filter changing output, strict filter failure, tolerant action, HTML vs TOC/plaintext independence, ordering and suppression.
4. site/provider: bind "site.hooks", defer the first snapshot to Boot so app providers can register Go filters before it, freeze at Boot, fire serve.started / site.reloaded; provider tests.
5. Docs: stub the hook contract page, update package docs; run gofmt/vet/race/just examples and lint; independent review; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented decision-14 on the Go side; no Lua work (site/lua bridge remains TASK-112).

What landed:
- site/hooks: one Registry of filters/actions for the fixed 14-name v1 catalogue, dot-namespaced with reflect-validated value/context types on typed AddFilter/AddAction; lowest-priority-first with registration-order tie-break (sorted insert); freeze at Boot rejects late registration with ErrFrozen; nil/empty registries short-circuit with 0 allocs (asserted via testing.AllocsPerRun). Explicit hook-side contexts/values (PageContext, SiteContext, Page, Frontmatter, Flags, TOCItem, Document) keep site/hooks free of an import cycle.
- site.Build: Options.Hooks (additive) and every catalogue hook wired: build.before; entry.frontmatter then entry.include during scan; markdown.source via a new content.Loader.BodyTransform seam before goldmark; markdown.html/page.toc/page.plaintext independently after render; entry.finalized; page.rendered; site.entries (slug order, reorder/suppress); search.document; build.after. Strict filters abort the build naming the hook; tolerant actions log and continue. Structural guards: entry.finalized may not change a slug, search.document may not change a document ID, site.entries may not invent or duplicate slugs.
- site/provider: binds "site.hooks" in Register; the first snapshot now builds in Boot (after Freeze), so app providers registered after site/provider can add Go hooks in their own Register; serve.started fires once routes are mounted and site.reloaded after a successful swap. The "site"/"site.renderer" bindings switched from Singleton to Bind so a pre-Boot resolution fails explicitly instead of caching a nil/error (regression-tested).
- Docs: docs/wiki/content/hooks.md (catalogue, contexts, Go registration, failure semantics, not-in-v1, static-export caveat), linked from welcome.md; CONTEXT.md Hook/Filter/Action vocabulary; package docs updated.

Decisions taken (all within decision-14): frontmatter filter runs before the include gate (include needs decoded meta/flags); site.entries value is the published slug list rather than page tables (reorder/suppress only, no invented pages); hooks are validated against the v1 catalogue so typos cannot silently never run; a derived Flags{Draft} joins site.Entry so entry.finalized flags are observable; content.Loader.BodyTransform is the markdown.source seam (a real extension point, not a test hook).

Evidence: go test -race ./... green; GOTOOLCHAIN=go1.26.11 just lint -> 0 issues; just examples green; ./hex site build docs/wiki/content emits /hooks/index.html. Two independent review rounds: round 1 blocked on the sticky pre-Boot binding and a docs over-claim (both fixed); round 2 verdict 5/5 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: new site/hooks package (registry, catalogue, typed contexts, strict Apply, tolerant Perform, freeze, fast path); site.Build + Options.Hooks wiring for all 14 v1 hooks; content.Loader.BodyTransform for markdown.source; site.Entry.Flags; site/provider binds site.hooks, builds in Boot, fires serve.started/site.reloaded; hook contract page + CONTEXT vocabulary; black-box tests in site/hooks, site, content and site/provider.
Why: implement decision-14's Go side without the Lua bridge (TASK-112), so apps can register Go filters/actions before Boot and the engine invokes them at documented build points.
Verification: gofmt clean, go build/vet, go test -race ./... (88 packages ok), GOTOOLCHAIN=go1.26.11 just lint 0 issues, just examples ok, CLI docs-site build emits /hooks/index.html. Independent reviewer: round 2 = 5/5 ACs PASS, 0 blocking findings.
Risks/notes: site/provider now builds its first snapshot at Boot rather than Register (required so app providers can register hooks first); the site/renderer bindings are non-caching so a pre-Boot resolve errors instead of sticking. The CLI `hex site build` carries no registry, so app-registered hooks apply to in-process builds only (documented).
<!-- SECTION:FINAL_SUMMARY:END -->
