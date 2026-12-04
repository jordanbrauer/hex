---
id: TASK-1
title: Fix hash.DefaultArgon2Params API bug
status: To Do
assignee: []
created_date: '2026-12-04T20:41:00Z'
labels:
  - bug
milestone: m-0
dependencies: []
references:
  - hash/hash.go
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
hash exports DefaultArgon2Params as a var of the unexported type argon2Params, so consumers cannot construct or modify params despite the doc comment claiming they can dial values. Either export the params type or provide an options-based API.
<!-- SECTION:DESCRIPTION:END -->
