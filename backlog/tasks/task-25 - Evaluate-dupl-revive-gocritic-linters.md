---
id: TASK-25
title: Evaluate dupl + revive + gocritic linters
status: To Do
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T14:46:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 25000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 5: highest false-positive/bikeshed risk of the audit group; land last if at all.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each of dupl, revive and gocritic has an explicit accept-or-decline decision recorded (in .golangci.yml comments and doc-4 row 5) with measured finding counts and a concrete rationale.
- [ ] #2 Accepted linters are enabled with documented settings (thresholds, rule/check selection, test handling); every resulting finding is fixed or carries a line-scoped //nolint:<linter> // reason. No blanket path/module exclusions.
- [ ] #3 Declined linters are documented with why (noise/bikeshed risk vs signal) and, where useful, a trigger for revisiting; they stay disabled rather than half-configured.
- [ ] #4 golangci-lint v2.12.2 (GOTOOLCHAIN=go1.26.5) is clean on default and --build-tags=integration; config verify passes; --enable=nolintlint reports no dead directives.
- [ ] #5 doc-4 row 5 updated; gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-07) from doc-4 row 5. This is an evaluation ticket as much as an enablement ticket: "land last if at all" gives explicit permission to decline a linter with evidence. Use the matching lint toolchain: GOTOOLCHAIN=go1.26.5 go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run --enable=dupl,revive,gocritic (and with tuned settings) to get realistic counts before deciding. Record counts/samples in the ticket notes either way.
<!-- SECTION:NOTES:END -->
