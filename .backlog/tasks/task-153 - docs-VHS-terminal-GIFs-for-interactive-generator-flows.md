---
id: TASK-153
title: 'docs: VHS terminal GIFs for interactive/generator flows'
status: To Do
assignee: []
created_date: '2026-12-08T00:43:00Z'
updated_date: '2026-12-21T19:53:00Z'
labels:
  - docs
  - site
  - tooling
  - icebox
milestone: m-24
dependencies: []
ordinal: 153000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Owner request (2026-12-07): docs polish - record terminal GIFs for the interactive/generator commands with Charmbracelet VHS (https://github.com/charmbracelet/vhs) and embed them in the relevant guides/reference pages.

Scope to decide at pickup: which flows are worth recording (e.g. `hex init` prompt flow, `hex make lua/controller/site` generator output, a short REPL demo), where tape sources and generated GIFs live (docs/wiki assets/public vs content-adjacent), and how they are published (committed GIFs with a regeneration recipe vs release artifact; avoid rebuilding GIFs on every CI run). Keep recordings deterministic (fixed terminal size/theme/font, no timing races), optimized for size, and accessible (alt text/caption plus a static fallback for reduced-motion). Document the VHS dependency as a contributor tool, not a framework dependency. No framework behavior changes; just docs assets and pages.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Tape scripts are committed under docs/wiki with a documented VHS version/setup and a `just` recipe to regenerate the GIFs deterministically.
- [ ] #2 At least one guide/reference page embeds a recorded GIF for a real interaction (e.g. `hex init` or a generator), with alt text/caption and an accessible static fallback.
- [ ] #3 GIFs are size-optimized and stored in the existing docs asset pipeline; local/CI docs builds handle them without external hosting or new framework dependencies.
- [ ] #4 The docs style guide notes the recording convention, and a regeneration/drift note exists (GIFs are committed artifacts, not rebuilt per CI run).
- [ ] #5 No production behavior changes; docs-site builds and asset checks stay green.
<!-- AC:END -->
