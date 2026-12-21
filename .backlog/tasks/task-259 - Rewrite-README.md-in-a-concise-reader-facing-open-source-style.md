---
id: TASK-259
title: Rewrite README.md in a concise, reader-facing open-source style
status: Done
assignee: []
created_date: '2026-12-21T20:02:00Z'
updated_date: '2026-12-21T20:12:00Z'
labels:
  - docs
milestone: m-1
dependencies: []
references:
  - README.md
  - AGENTS.md
  - CONTRIBUTING.md
  - docs/wiki/content/
  - docs/adr/
type: docs
ordinal: 259000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The README has accumulated iterations in place (repair notes, caveats, scaffolding-heavy detail) and lacks a deliberate reader-facing editorial pass. Rewrite it so a first-time reader learns what hex is, who it is for, and why it exists before reaching installation details.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Opening presents hex as "a post-modern application framework" near the top; the body defines that phrase in concrete framework terms rather than leaving it as a slogan.
- [x] #2 Top-level narrative is written for a first-time reader: what hex is, who it is for, why it exists, and a short orientation before install.
- [x] #3 Structure uses concise headings and prose/tables only where they aid scanning; per-package detail defers to docs/wiki and reference pages instead of duplicating them.
- [x] #4 Tone is succinct and descriptive: no emoji, no superlatives or marketing language, no in-place toolchain caveats or repair notes; neutral, academic-leaning register throughout.
- [x] #5 Every command, package list, link, and release tag is verified accurate against the repository tree and current release.
- [x] #6 Length is materially reduced or justified section by section; badge block, license, and contribution pointers are retained.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read the approved draft and TASK-259 ACs; verify every claim against the repository tree, justfile, docs links, and current release tag v0.0.8-alpha.
2. Rewrite README.md in concise reader-facing prose: open with "post-modern application framework", define it concretely, orient App/Container/Provider/Model/CLI, keep install/quick start/packages/documentation/examples/development/contributing/license sections.
3. Verify relative links resolve, package names match top-level directories, commands and flags match cmd/hex and justfile, release tag matches git tag; run relevant repo gate (go build/vet/test or just check as appropriate).
4. Independent reviewer subagent checks ACs against diff; fix findings; check off ACs with evidence and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Rewrote README.md from the approved writer's draft with a compact top-level-only package table; final README is 178 lines vs 377 before (-53%). Verified all relative links resolve, all table packages exist in the tree, hex init/make flags and commands match cmd/hex and templates, just recipes match justfile, and release tag v0.0.8-alpha matches git tag and hex.rb. Changed 'lists component flags' to 'including' after review note. 'just check' passed: fmt-check, lua-check, man-check, golangci-lint (0 issues), go vet, go test -race, just examples. Independent fresh-agent review: 6/6 ACs PASS, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Comments

<!-- COMMENTS:BEGIN -->
created: 2026-12-21T20:12:00Z

---

Follow-up: removed internal-only references (.backlog plan, docs/adr, docs/wiki deep links, CONTEXT.md, AGENTS.md) from README per owner; README now 169 lines, links only to public repo docs (CONTRIBUTING, SECURITY, CODE_OF_CONDUCT, LICENSE, examples).

---
<!-- COMMENTS:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Rewrote README.md in a concise reader-facing open-source style: opens with 'a post-modern application framework' and defines it concretely, adds first-time-reader narrative and Orientation before Install, trims package detail to a top-level package table that defers to docs/wiki, removes marketing language and toolchain caveats, and retains badges, license, and contribution links. Verification: just check green; relative-link, package-tree, command/flag, justfile recipe, and release-tag checks verified; independent review 6/6 ACs PASS. Risk: README-only docs change, no runtime behavior affected.
<!-- SECTION:FINAL_SUMMARY:END -->
