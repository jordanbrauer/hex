---
id: TASK-1
title: Fix hash.DefaultArgon2Params API bug
status: Done
assignee: []
created_date: '2026-12-04T20:41:00Z'
updated_date: '2026-12-04T21:44:00Z'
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

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Exported Argon2Params with documented fields; replaced the mutable DefaultArgon2Params var with a DefaultArgon2Params() func returning fresh OWASP defaults (no global mutable state, no aliasing between callers); added validate() rejecting zero/weak params with minimums per RFC 9106/OWASP. Zero in-repo callers existed, so no breakage. 3 new tests: custom-params round-trip (verifies params embed in PHC string), validation table, fresh-value guarantee. gofmt/vet/race green.
<!-- SECTION:NOTES:END -->
