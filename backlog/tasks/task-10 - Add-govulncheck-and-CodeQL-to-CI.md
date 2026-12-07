---
id: TASK-10
title: Add govulncheck and CodeQL to CI
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-07T03:19:00Z'
labels:
  - ci
milestone: m-6
dependencies: []
references:
  - backlog/docs/doc-4 - Static-Analysis-Audit.md
ordinal: 10000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
backlog/docs/doc-4 - Static-Analysis-Audit.md lists govulncheck and CodeQL as planned but not started.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 A `just vuln` recipe runs govulncheck over ./... using a pinned version (via go run outside go.mod or the official action), documented in the recipe comment; it fails on findings.
- [ ] #2 A CI job runs govulncheck on push to main and PRs (ubuntu, Go from go.mod), pinned, with the same behaviour as the local recipe; workflow YAML passes actionlint.
- [ ] #3 .github/workflows/codeql.yml exists with the standard Go query pack: triggers on push/PR to main plus a weekly schedule, permissions security-events: write, init → autobuild → analyze pinned to github/codeql-action v3.
- [ ] #4 doc-4 status table marks rows 1-2 done, and AGENTS.md/CONTRIBUTING.md CI job lists mention the security workflows; no stale "planned but not started" claims remain.
- [ ] #5 No new module dependencies; gofmt/vet/race still green; the workflow files are valid YAML and actionlint-clean.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Written at pickup (2026-12-06) from doc-4 rows 1-2. Keep this ticket to CI/tooling: no application code changes, no go.mod additions (govulncheck runs via the pinned action or go run outside the module graph).
<!-- SECTION:NOTES:END -->
