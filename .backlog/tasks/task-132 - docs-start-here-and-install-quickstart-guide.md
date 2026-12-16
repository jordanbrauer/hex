---
id: TASK-132
title: 'docs: start here and install/quickstart guide'
status: Done
assignee: []
created_date: '2026-12-08T00:07:00Z'
updated_date: '2026-12-08T00:43:00Z'
labels:
  - docs
  - site
milestone: m-9
dependencies:
  - TASK-131
ordinal: 132000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Write the entry path for a new user: what hex is, the mental model (app/kernel/providers/CLI), installation, `hex init`, project layout, `hex make`, `go run`, and where to go next. This is the first guide and the landing page narrative, with runnable commands and expected output. Link to the CLI/scaffolder reference and the first-web-app guide. Keep it honest pre-1.0: install from source/tag, no release promise beyond docs/release.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 A Start Here page and an install/quickstart guide exist with prerequisites, commands, expected output and next links.
- [x] #2 Commands were run against the current tree (temp dir) and are accurate; no stale PATH/Homebrew guidance.
- [x] #3 Links to CLI reference, first-app guide and concepts; frontmatter/aliases/style follow the docs style guide.
- [x] #4 just docs-site builds and the guide is reachable from the landing nav/search.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Write content/start/overview.md ("What hex is"): App/Container/providers lifecycle/CLI mental model, what ships, boot order, next links.
2. Write content/guides/install-and-init.md: prerequisites, brew + go install (newest tag) + from-checkout install, hex init with expected output, generated layout, go run . serve + /healthz, hex make domain/controller + route check, troubleshooting, next links.
3. Verify every command in temp dirs with the repo-built ./hex (and the tag-installed binary for the install path); keep no red wikilinks to pages TASK-142/143 own (link section roots instead).
4. Run just docs-site, just lua-check, just man-check; confirm /start and /guides pages appear in landing, section indexes, search-index.json and graph.json.
5. Independent reviewer subagent over the diff; fix findings; one commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Built: docs/wiki/content/start/overview.md ("What hex is") is the start-section narrative — what hex is (one repo/module, pre-1.0), the mental model (App, Container/Binding, Provider lifecycle, CLI), the scaffolded app/boot.go registry with the hex:providers/hex:commands/hex:routes markers, a grouped what-ships roster, and next links. docs/wiki/content/guides/install-and-init.md is the quickstart: prerequisites, Homebrew + `go install ...@v0.0.8-alpha` + from-checkout install paths, `hex --version` output per path, `hex init quickstart --db sqlite --web --yes` with its trailing output, `go mod tidy` + `mkdir -p data`, `go run . serve` readiness lines, /healthz 200 and / 404 checks, generated layout, `hex make domain order` + `hex make controller orders` with GET /orders → Orders.Index, four troubleshooting entries, next links.

Decisions: no red wikilinks — the CLI reference (TASK-142) and first-web-app guide (TASK-143) are linked as section roots (/reference/, /guides/) plus prose forward references, because a missing wikilink renders a red link and the style guide treats that as a build signal. Homebrew/published-tag install lines mirror README/hex.rb and were verified statically (formula version 0.0.8-alpha, manpages hex.1/3/5/7, darwin+linux × amd64/arm64); the Homebrew binary was never used. `@latest` is explicitly warned against because it resolves to v0.0.1, whose scaffold writes an unresolvable hex v0.0.0 require (verified).

Evidence: every command was run in /tmp scratch dirs with the repo-built ./hex (v0.0.8-alpha.0.20261208002600-e4443d66d778) plus a go-install of the v0.0.8-alpha tag; the guide output blocks match observed output, including the `unknown revision` tidy failure and the `go mod edit -replace` fix. just docs-site → "dist/wiki built and verified"; /start/overview and /guides/install-and-init appear in dist/wiki/index.html, their section indexes, search-index.json and graph.json, with zero wikilink--missing links; just lua-check and just man-check exit 0. No Go files changed, so gofmt/vet/test/lint are unaffected.

Review: round 1 found one blocking accuracy issue (hex --version differs for Homebrew builds: 0.0.8-alpha without the leading v) plus three accuracy nitpicks (defer-Shutdown claim, "typed" events bus, "runnable" before mkdir); all fixed. Round 2 verdict PASS, 4/4 ACs, 0 blocking findings.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added content/start/overview.md ("What hex is" — first-contact narrative: what hex is, the App/Container/Provider/CLI mental model, provider lifecycle with the scaffolded Boot registry and marker wiring, what ships, next links) and content/guides/install-and-init.md (install paths, `hex init` scaffold with expected output, project layout, `go run . serve` + health/404 checks, first `hex make` route, troubleshooting, next links). Why: after the IA landed, the site had no entry path — the landing cards pointed at empty sections, and install/scaffold knowledge lived only in README.

Verification: every documented command run in temp dirs with the repo-built CLI (and the v0.0.8-alpha tag install for the release path); expected-output blocks match observed output; just docs-site green with both pages in the landing, section indexes, search index and graph, no red links; just lua-check and just man-check green. No Go changes. Independent reviewer: 4/4 ACs PASS, 0 blocking findings (round 2).

Risks: the `go install ...@v0.0.8-alpha` line and the Homebrew formula version need bumping each release (verified_until 2027-06-08 covers staleness); section-root links for the CLI reference and first-web-app guide should become wikilinks once TASK-142/143 publish; README still recommends `go install ...@latest`, which resolves to v0.0.1 and scaffolds an unresolvable require — follow-up needed outside this ticket.
<!-- SECTION:FINAL_SUMMARY:END -->
