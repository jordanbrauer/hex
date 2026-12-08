---
id: TASK-156
title: 'scaffolder: fix generator bugs found by the docs audit'
status: To Do
assignee: []
created_date: '2026-12-08T19:33:00Z'
labels:
  - scaffolder
  - bug
milestone: m-10
dependencies: []
ordinal: 156000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Follow-up from m-9 docs QA. Real scaffolder/generator behavior fixes, each with a regression test and no unrelated features:

- `hex make frontend` appends `public/js/` to `.gitignore`, ignoring `public/js/app.js` it just wrote.
- `hex make command user:list` writes unparseable Go.
- Fresh `hex init` needs `data/` for the default sqlite DSN; decide create-at-init vs a clear first-run error/template docs.
- Scaffolded `main.go` defers `kernel.Shutdown` before `os.Exit`, so shutdown never runs.
- Scaffold `repl.toml` says Teal default while the value is fennel; `--mode` help omits fennel.
- `hex make domain` template comment promises `// hex:repl` wiring the generator does not do.
Keep generated projects building and `just examples` green; update templates/tests/docs accordingly.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 Each listed bug is reproduced, fixed, and covered by a regression test or generator harness assertion.
- [ ] #2 A fresh scaffold builds/runs (including the sqlite data path) and `repl` mode/help/docs agree.
- [ ] #3 Generated projects remain gofmt-clean and no unrelated generator behavior changes.
- [ ] #4 gofmt/build/vet/test-race, just examples, lua-check/man-check and lint green.
<!-- AC:END -->
