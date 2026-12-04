---
id: TASK-36
title: Convert white-box test files to black-box _test packages
status: To Do
assignee: []
created_date: '2026-12-04T22:32:00Z'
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
