---
id: TASK-93
title: 'hex/bdd: use gobdd''s fs feature source instead of temp-dir materialisation'
status: Done
assignee: []
created_date: '2026-12-06T21:16:00Z'
updated_date: '2026-12-17T16:26:00Z'
labels:
  - bdd
  - chore
milestone: m-18
dependencies: []
references:
  - docs/adr/0015-bdd-wraps-gobdd.md
  - bdd/bdd.go
type: chore
ordinal: 93000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Raised by TASK-83 (ADR consequence sweep). gobdd v1.1.4 exports `WithFeaturesFS(fs fs.FS, patterns ...string)` (gobdd_go1_16.go), so ADR-0015's temp-dir bridge is no longer required: the remaining work is hex-side. Point `NewSuiteFS` straight at the consumer's `fs.FS` and delete the `t.TempDir()` materialisation. Two details to keep: gobdd's fs source silently yields zero features when nothing matches, so NewSuiteFS must retain an explicit glob/no-match check to preserve today's `Fatalf`; and `materialiseFeatures`' `filepath.Base` flattening (which silently overwrote colliding leaf names for nested globs such as `features/*/*.feature`) disappears with the extraction. Add a nested-glob regression test since none exists.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 NewSuiteFS passes the fs.FS to gobdd via WithFeaturesFS; no temp-dir materialisation remains.
- [x] #2 NewSuiteFS still fails the test explicitly when the glob matches nothing (gobdd's fs source silently yields zero features).
- [x] #3 The fs option is re-exported (or documented) so consumers can hand an fs.FS to the standard constructor too; TestingTB narrows back to gobdd.TestingT.
- [x] #4 Tests cover embedded features and a nested glob (none exists today); bdd package docs and ADR-0015 state features are read from the fs.FS directly.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Rewrite bdd.NewSuiteFS to validate glob/no-match then pass fs.FS via gobdd.WithFeaturesFS; delete temp-dir materialisation and narrowed TestingTB surface (alias gobdd.TestingT).
2. Re-export WithFeaturesFS option for NewSuite consumers; update bdd package docs.
3. Add/strengthen black-box tests and testdata: embedded feature assertion, WithFeaturesFS on NewSuite, malformed/no-match glob, nested colliding-leaf glob fixture.
4. Update ADR-0015 and bdd reference docs to state direct fs.FS reads.
5. Run gofmt, build, vet, race, architecture, lint, docs-site; spawn reviewer; update ticket and commit once.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented TASK-93. bdd.NewSuiteFS now validates fs.Glob (error/no-match Fatalf) and passes the caller's fs.FS to gobdd via WithFeaturesFS; materialiseFeatures and temp-dir writes are deleted. Re-exported WithFeaturesFS for NewSuite consumers and narrowed TestingTB to an alias of gobdd.TestingT. Added embedded-scenario assertions, NewSuite+WithFeaturesFS coverage, and a nested-glob fixture pair with colliding counter.feature leaf names that asserts both scenarios run. Updated bdd package docs, ADR-0015, and docs/wiki reference/bdd.md to describe direct fs.FS reading.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: bdd.NewSuiteFS reads features directly from fs.FS through gobdd.WithFeaturesFS and retains explicit fs.Glob error/no-match Fatalf checks; deleted temp-dir materialisation; re-exported WithFeaturesFS; narrowed TestingTB to gobdd.TestingT; added nested colliding-leaf fixtures and tests; updated package docs, ADR-0015, and BDD reference docs. Why: gobdd v1.1.4 exposes an fs source, removing the temp-dir bridge and filepath.Base flattening bug. Verification: gofmt clean, go build ./..., go vet ./..., go test -race -count=1 ./..., architecture tests, golangci-lint run ./... (0 issues), just docs-site, reviewer subagent all 4 ACs PASS with no blocking findings. Risks: none known; no acceptance/Lua layout changes made.
<!-- SECTION:FINAL_SUMMARY:END -->
