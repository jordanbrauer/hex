---
id: TASK-111
title: 'site: build-time hooks registry (filters/actions, decision-14)'
status: To Do
assignee: []
created_date: '2026-12-07T01:19:00Z'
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
- [ ] #1 site/hooks exists with the priority registry, typed contexts, freeze-after-Boot and empty-registry fast path, with black-box tests (ordering, tie-break, failure policy).
- [ ] #2 site.Build (serve + build paths) invokes every v1 hook at its documented point; HTML vs TOC/plaintext independence is tested.
- [ ] #3 Strict vs tolerant failure policy is implemented and tested; no hook can silently corrupt output.
- [ ] #4 Provider binds site.hooks; Go filter registered in a fixture is observable in a build; docs contract page stubs out (full docs can land with the Lua bridge).
- [ ] #5 No Lua work in this ticket; gofmt/vet/race green.
<!-- AC:END -->
