---
id: TASK-184
title: 'Fix govulncheck failures: x/net and Go stdlib advisories'
status: To Do
assignee: []
created_date: '2026-12-16T18:45:00Z'
updated_date: '2026-12-16T18:45:00Z'
labels:
  - ci
  - security
  - vuln
dependencies: []
ordinal: 184000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
CI run 49874839143 fails in the vuln job. govulncheck reports: GO-2026-7052 and GO-2026-7051 in golang.org/x/net v0.63.0 (fixed in v0.64.0); and GO-2026-7049, GO-2026-7039, GO-2026-7037 in Go standard library via Go 1.26.11 (fixed in Go 1.26.12). Bump the module/toolchain requirements and verify the vuln job is clean without masking real findings.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 go.mod/go.sum require golang.org/x/net >= v0.64.0 (resolving GO-2026-7052 and GO-2026-7051) and Go >= 1.26.12 (resolving GO-2026-7049, GO-2026-7039, GO-2026-7037) consistently across root and affected modules.
- [ ] #2 just vuln passes clean with no advisory suppression or ignore configuration.
- [ ] #3 go test -race ./..., just build, and just examples pass; any required toolchain/CI version notes are updated.
- [ ] #4 The CI vuln job is green on the resulting commit.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
CI evidence: run 49874839143 vuln job failed with GO-2026-7052/7051 in x/net v0.63.0 and GO-2026-7049/7039/7037 in Go 1.26.11; fixed versions x/net v0.64.0 and Go 1.26.12.
<!-- SECTION:NOTES:END -->
