---
id: TASK-262
title: 'cmd/hex: stop defaulting SQLite DSN to repo-relative ./data'
status: Done
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T20:18:00Z'
labels:
  - cli
  - scaffolder
  - config
  - dx
milestone: m-25
dependencies: []
type: enhancement
ordinal: 262000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Feedback from the jobhunt build: the init database template defaults to `dsn = "./data/{{.BinaryName}}.db"`, creating a repo-local `data/` artifact and an XDG-incorrect default for desktop/CLI apps. Current mitigation is `data/.gitkeep` + gitignore (TASK-156); `--db none` exists but the default stays relative.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Default init scaffold no longer silently relies on a repo-relative ./data/<binary>.db path: choose and document an OS-appropriate state path default, or make the DB provider opt-in/none by default.
- [x] #2 Scaffold tests cover the chosen default; init and config reference docs (and manpages if flags change) describe where the default database lives and how to override it.
<!-- AC:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Replaced scaffolded repo-local ./data SQLite DSN with runtime OS state path via sqlite.DefaultPath + db/provider DefaultDSN; removed data artifacts; updated tests, docs, and manpages.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: sqlite.DefaultPath OS-state resolution, provider DefaultDSN on empty config, scaffold empty DSN + provider wiring, test isolation, docs/manpages. Why: TASK-262 XDG/state-correct default. Verification: gofmt clean, go build, go vet, go test -race, just examples, golangci-lint, git diff --check; just check post-commit. Risks/follow-ups: published framework config emits empty dsn requiring explicit/default resolver; Windows reserved segment validation minimal.
<!-- SECTION:FINAL_SUMMARY:END -->
