---
id: TASK-36
title: Convert white-box test files to black-box _test packages
status: To Do
assignee: []
created_date: '2026-12-04T22:32:00Z'
updated_date: '2026-12-06T21:19:00Z'
labels:
  - tests
  - tech-debt
milestone: m-0
dependencies: []
ordinal: 36000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
12 test files predate the black-box test convention (AGENTS.md: Test packages and boundaries) and use the internal package: cmd/hex/app/command/{init/cmd_test,root_test,plugin_test,docs_test}.go, cmd/hex/domain/generator/{service,case,cli}_test.go, tui/components/repl/repl_test.go, lua/repl/{complete,eval,tabulate,repl}_test.go. Convert each to package <pkg>_test exercising only exported API; where a test reaches for internals, treat it as an API design gap (export a real option/constructor) rather than keeping the white-box test. examples/swapi/main_test.go is exempt (package main cannot be imported).
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [ ] #1 All 12 listed files use package <pkg>_test; the repo has zero white-box test packages apart from package main (examples/swapi/main_test.go exempt).
- [ ] #2 Converted tests exercise only exported API: no test-only exported methods, unexported seams, or mutable globals added anywhere. Where a test used internals, the behaviour is reached through the public surface (Console/Eval/Completer, cobra commands, generator.Service) or a genuinely public option/constructor.
- [ ] #3 Behavioural coverage is preserved: every old test maps to a new test or to a documented public-path equivalent; no assertion is dropped silently and before/after test counts per package are recorded in the notes.
- [ ] #4 Any production API added is a real, documented option/constructor (docstrings + its own test), justified in the notes; no debug helpers exported just for tests.
- [ ] #5 gofmt clean, go vet, go test -race ./... green.
<!-- AC:END -->
