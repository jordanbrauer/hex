---
id: TASK-262
title: 'cmd/hex: stop defaulting SQLite DSN to repo-relative ./data'
status: To Do
assignee: []
created_date: '2026-12-22T01:51:00Z'
updated_date: '2026-12-22T02:51:00Z'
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
- [ ] #1 Default init scaffold no longer silently relies on a repo-relative ./data/<binary>.db path: choose and document an OS-appropriate state path default, or make the DB provider opt-in/none by default.
- [ ] #2 Scaffold tests cover the chosen default; init and config reference docs (and manpages if flags change) describe where the default database lives and how to override it.
<!-- AC:END -->
