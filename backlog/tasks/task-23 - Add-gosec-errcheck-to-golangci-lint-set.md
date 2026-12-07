---
id: TASK-23
title: Add gosec + errcheck to golangci-lint set
status: To Do
assignee: []
created_date: '2026-12-04T20:53:00Z'
updated_date: '2026-12-07T03:49:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 23000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Static-analysis audit row 3: bug-pattern linters with low false-positive risk. Ratchet up per .golangci.yml's documented stance; document why each is included inline like the existing exclusions.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 .golangci.yml enables `gosec` and `errcheck` with settings/exclusions documented inline in the existing style (why each rule/setting is on, why any exclusion is narrow).
- [ ] #2 Every finding is triaged: real issues fixed; intentional ones carry a line-scoped //nolint:<linter> // <reason>; no blanket path/module exclusions and no linter disabled wholesale.
- [ ] #3 `golangci-lint run` (v2.12.2, built against the local toolchain) is clean locally on the default and -tags=integration trees; the CI qa job stays green.
- [ ] #4 Behaviour is unchanged except for fixes the linters prove necessary; tests cover any changed behaviour; doc-4 row 3 is marked done.
- [ ] #5 gofmt clean, go build/vet (incl. -tags=integration), go test -race ./..., just examples green.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 row 3. Local golangci-lint binary cannot decode the local Go export data; build the matching version instead: `go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.12.2 run` (or go install the same version) — that compiles against the local toolchain and reproduces CI qa. If the finding count is unmanageable, stop and report counts per rule rather than blanket-suppressing.
<!-- SECTION:NOTES:END -->
