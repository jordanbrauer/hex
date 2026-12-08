---
id: TASK-141
title: 'docs: reference — testing (bdd, webtest, hextest)'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T15:53:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 141000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Breadth-first reference batch for testing: bdd (Gherkin suites, feature FS), webtest (HTTP/DOM client, BDD steps, gaps such as missing post-form step), hextest (app bootstrapping). Include runnable examples and the black-box test conventions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Pages cover bdd/webtest/hextest with accurate APIs and current gaps (unimplemented steps).
- [x] #2 Runnable examples are verified against tests/examples.
- [x] #3 Links to guides and cross-links correct; build/search clean.
- [x] #4 Independent reviewer verifies claims against source.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Read bdd, webtest, webtest/bdd, hextest sources/tests and ADR-0015; verify actual behaviour (client lifecycle, step list, redirects, content types).
2. Write docs/wiki/content/reference/bdd.md, webtest.md, webtest/bdd.md, hextest.md with style-guide frontmatter, API tables, verified examples and current gaps.
3. Verify every Go/Gherkin snippet in a scratch module (replace => repo) and grep/log evidence for behavioural claims.
4. Run just docs-site, confirm pages in index/search/graph and zero red wikilinks; run gofmt/vet/build/test-race and lua/man checks.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Wrote four reference pages under docs/wiki/content/reference/: bdd.md (BDD suites), webtest.md (Web testing), webtest/bdd.md (Web acceptance steps), hextest.md (App in tests). Documented actual behaviour, not package-doc aspirations: webtest/bdd factory runs once per suite (client shared across scenarios), the advertised 'I post form to' step is not registered, 'I should be redirected to' cannot pass because the client follows redirects, NewSuite with an unmatched glob passes silently, NewSuiteFS wraps its no-match fatal, a Scenario Outline row with an undefined step panics gobdd, and hextest/config isolation limits (process-wide config default, no per-namespace TOML env selection, web provider's real listener). Documented the forced hexprovider alias in a Providers() helper. Evidence: every Go/Gherkin snippet reproduced and run in a scratch consumer module (replace => repo): bdd counter example, webtest Dashboard example, webtest/bdd acceptance example with a messages.DataTable custom step, hextest spy/Boot example, Providers() helper. Behaviour probes confirmed failure strings, redirect following, header/cookie semantics, hook order, nested-glob flattening.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added the testing reference batch: BDD suites (hex/bdd), Web testing (hex/webtest), Web acceptance steps (hex/webtest/bdd), and App in tests (hex/hextest). Each page follows the docs style guide, carries package/related infoboxes, exact API tables, verified Go/Gherkin examples, failure-mode tables, ownership notes, and GoDoc/ADR links. Current gaps are stated as behaviour: the unregistered POST-form step the package doc advertises, redirect following that makes the redirect step unusable, one client per suite in webtest/bdd, NewSuite's silent zero-feature run, and hextest's process-wide config/config-layer limits. Verification: just docs-site passed with the four pages in the reference index, search index and graph, and zero red wikilinks; gofmt/go build/go vet/go test -race/go lint/lua-check/man-check clean; all snippets executed in a scratch consumer module; two independent review rounds, final verdict no blocking findings.
<!-- SECTION:FINAL_SUMMARY:END -->
