---
id: TASK-24
title: Enable complexity linters (gocognit, funlen, maintidx)
status: To Do
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T13:37:00Z'
labels:
  - ci
  - tech-debt
milestone: m-6
dependencies:
  - TASK-11
references:
  - backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 24000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 4: requires per-function //nolint triage for known outliers first (tui/markup/markup.go:parse at 109 cognitive — TASK-11, repl Update at 51, config.Load at 32). Depends on TASK-11.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 .golangci.yml enables gocognit, funlen and maintidx with documented thresholds and inline rationale; no blanket path/module exclusions and no linter disabled after the fact.
- [ ] #2 Every finding is triaged: behaviour-preserving refactors where sensible (at minimum the TASK-11 leftovers: tableBuilder.render, styleFromElement), line-scoped //nolint:<linter> // <reason> only for inherently branchy functions (Update switches, config loading, parser stages).
- [ ] #3 golangci-lint v2.12.2 built against go1.26.5 (GOTOOLCHAIN=go1.26.5) is clean with default and --build-tags=integration; --enable=nolintlint reports no dead directives; CI qa stays green.
- [ ] #4 Refactors are behaviour-preserving with tests; no public API changes; doc-4 row 4 marked done.
- [ ] #5 gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 row 4. TASK-11 already reduced parse 109→8; this ticket inherits its deliberately-left outliers: tui/markup/table.go (*tableBuilder).render 26, styleFromElement 24, plus repl Update 51, config.Load 32, init scaffold 30 and any others the thresholds surface. Local lint must be built against the module toolchain: `GOTOOLCHAIN=go1.26.5 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run` (the Homebrew/default 1.27 binary cannot decode its own stdlib export data). Pick thresholds that catch the real outliers without turning the repo into nolint soup; document the choice inline.
<!-- SECTION:NOTES:END -->
