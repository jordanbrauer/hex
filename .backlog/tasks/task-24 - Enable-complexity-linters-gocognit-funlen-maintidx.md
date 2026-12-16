---
id: TASK-24
title: Enable complexity linters (gocognit, funlen, maintidx)
status: Done
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T14:05:00Z'
labels:
  - ci
  - tech-debt
milestone: m-6
dependencies:
  - TASK-11
references:
  - .backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 4: requires per-function //nolint triage for known outliers first (tui/markup/markup.go:parse at 109 cognitive — TASK-11, repl Update at 51, config.Load at 32). Depends on TASK-11.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 .golangci.yml enables gocognit, funlen and maintidx with documented thresholds and inline rationale; no blanket path/module exclusions and no linter disabled after the fact.
- [x] #2 Every finding is triaged: behaviour-preserving refactors where sensible (at minimum the TASK-11 leftovers: tableBuilder.render, styleFromElement), line-scoped //nolint:<linter> // <reason> only for inherently branchy functions (Update switches, config loading, parser stages).
- [x] #3 golangci-lint v2.12.2 built against go1.26.5 (GOTOOLCHAIN=go1.26.5) is clean with default and --build-tags=integration; --enable=nolintlint reports no dead directives; CI qa stays green.
- [x] #4 Refactors are behaviour-preserving with tests; no public API changes; doc-4 row 4 marked done.
- [x] #5 gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add gocognit (min 23), funlen (100/60) and maintidx (20) to .golangci.yml with inline rationale.
2. Refactor tui/markup render + styleFromElement (TASK-11 leftovers) and split the attribute-style test table.
3. Refactor config.Load, build.resolve, view.New, site.MakeFreshnessBar into named phases.
4. Refactor cmd/hex init (New, runInitPrompts, scaffold), publish.New, site build Export + its two dogfood tests, site serve Serve + watch.
5. Refactor site.Build, site/provider.mount, ai/provider.Register, lua/repl runInteractive, lua/plugin FlagConfig.Register + flagsFn, searchtest.Contract.
6. Line-scoped nolint only where the branchiness is inherent (repl Update message switch).
7. Verify: lint clean on both build-tag trees + nolintlint, gofmt, build, vet, test -race, just examples, gen-man drift; update doc-4 row 4.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 row 4. TASK-11 already reduced parse 109→8; this ticket inherited its deliberately-left outliers (tui/markup/table.go (*tableBuilder).render 26, styleFromElement 24) plus repl Update 51, config.Load 32, init scaffold 30 and the rest the chosen thresholds surface.

Thresholds, documented inline in .golangci.yml: gocognit min-complexity 23 — one below the lowest known outlier after TASK-11 (styleFromElement at 24), so the ratchet sits under every function this pass cleaned; the band just below is ordinary table-driven tests, flat option plumbing, and content's Loader.Scan at exactly 23. funlen 100 lines / 60 statements — upstream 60/40 flags more than 30 functions in this tree, overwhelmingly test tables and constructors. maintidx under 20 — upstream default; the tree's lowest score is 21 (the suppressed Bubble Tea Update switch) and everything else is 29 or above, so it is a floor rather than a tripwire.

Triage result: 24 findings across 24 functions, 23 functions refactored behaviour-preservingly, exactly one line-scoped suppression (tui/components/repl (Model).Update, gocognit+funlen, Bubble Tea message switch). Both mandated TASK-11 leftovers are now 2 and 4 cognitive. No public API changes. Tests: existing behavioural suites cover every refactor (markup table + attribute rendering, config Load, build metadata, view scan, site FreshnessBar width, site build/serve end-to-end, site provider routes, ai provider boot, lua plugin flags, search driver contract); the two site Build dogfood tests were split into named assertion helpers, markup's attribute-style table split into colour-tag and badge tests, and site/freshness_test.go now covers MakeFreshnessBar apportioning, the rounding-to-zero bump and the empty guards.

Evidence: golangci-lint v2.12.2 under GOTOOLCHAIN=go1.26.5 reports 0 issues with default tags, with --build-tags=integration and with --enable=nolintlint; gofmt -l . empty; go build ./...; go vet ./... and -tags=integration; go test -race ./... green; just examples green; go run ./cmd/hex gen-man produced no diff. doc-4 row 4 updated to Done.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Enabled gocognit (min-complexity 23), funlen (100 lines / 60 statements) and maintidx (under 20) in .golangci.yml with inline threshold rationale; no path, module or rule-level exclusions. Triaged all 24 findings: 23 functions refactored behaviour-preservingly (tui/markup table rendering and style resolution, config.Load, build metadata resolution, view template scan, site.MakeFreshnessBar, site.Build, cmd/hex init/publish/site build/site serve, ai provider registration, site provider route mounting, lua plugin flag wiring and REPL mode table, searchtest driver contract), one line-scoped //nolint:gocognit,funlen on the Bubble Tea Update message switch. Added site/freshness_test.go for MakeFreshnessBar branches, split the two site Build dogfood tests into assertion helpers, split markup's attribute-style table into colour-tag and badge tests. No public API changed; doc-4 row 4 marked Done.

Verification: golangci-lint v2.12.2 built with GOTOOLCHAIN=go1.26.5 reports 0 issues on the default tree, with --build-tags=integration, and with --enable=nolintlint; gofmt -s -l . clean; go build ./...; go vet ./... and -tags=integration; go test -race ./... green; just examples green; go run ./cmd/hex gen-man leaves docs/man unchanged. Independent review: 5/5 ACs pass, 0 blocking findings.

Risk: threshold choices are a judgement call (gocognit 23 is one below the lowest cleaned outlier; funlen 100/60 sits above upstream to avoid flagging long test tables). Future functions crossing them will need the same refactor-or-suppress triage.
<!-- SECTION:FINAL_SUMMARY:END -->
