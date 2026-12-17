---
id: TASK-30
title: 'REPL: fuzzy (middle-of-word) completion'
status: Done
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-17T04:34:00Z'
labels:
  - feature
  - repl
milestone: m-16
dependencies: []
references:
  - docs/wiki/content/reference/repl.md
ordinal: 30000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Upgrade REPL completion matching from prefix-only to fzf-style middle-of-word/fuzzy matching across the new completion seams: Lua evaluator completion in lua/repl/complete.go (via repl/lua) and colon-command/mode/model argument completion in hex/repl. Keep insertion/cycling behavior and the (value, err) REPL contract unchanged.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Completion matching finds middle-of-word/subsequence matches (for example an interior fragment of a Lua global/member or colon command) while ranking exact/prefix matches ahead of fuzzy matches and keeping deterministic ties; empty input/prefix preserves sorted all-candidate behavior.
- [x] #2 Matching applies consistently to Lua globals and nested table member completion and colon command names/mode/model argument completions; existing case sensitivity is preserved per surface and underscore-prefixed Lua internals remain hidden.
- [x] #3 Tab insertion range (prefixStart), single-candidate auto-completion, Shift+Tab cycling, no-match behavior, and colon-command fallback remain correct; no new external dependency.
- [x] #4 Black-box tests cover middle-of-word Lua global/member matches, command/mode/model matches, ranking, case/underscore rules, no match, prefix replacement and cycling; docs/wiki REPL reference describes fuzzy completion.
- [x] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add documented deterministic fuzzy ranking helper in hex/repl (exact > prefix > contiguous substring > subsequence, stable ties, empty query preserves order).
2. Apply the helper to Lua global/member completion in lua/repl with case-sensitive matching and underscore hiding, and to colon command names, :mode arguments, and :models arguments with existing case rules.
3. Add black-box tests for middle-of-word/subsequence Lua and command/mode/model matches, ranking/ties, case/underscore rules, no match, prefixStart/replacement, single-candidate completion, cycling, and colon fallback.
4. Update REPL reference/guide completion docs.
5. Run gofmt, build, vet, race tests, architecture tests, lint, lua-check, docs-site; review and commit.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Implemented shared deterministic fuzzy completion ranking in repl/complete.go (RankCandidates: exact > prefix > contiguous substring > subsequence, earlier start/tighter span, stable ties, empty query preserves source order). Applied case-sensitively to Lua globals/members in lua/repl/complete.go (underscore names hidden, names pre-sorted) and to command names (:mode, :models) with command/mode folded case normalization and case-sensitive model matching. Core repl has no new forbidden imports; no new dependencies. Preserved prefixStart/insertion/cycling/single-candidate/no-match/colon fallback behavior. Added black-box tests across repl/complete_test.go, repl/commands_test.go, repl/introspection_test.go, lua/repl/complete_test.go and updated docs/wiki/content/reference/repl.md, guides/lua-scripting-and-repl.md, and reference/lua/repl-hooks.md.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Changed: added repl.RankCandidates fuzzy matching/ranking helper and wired it into Lua global/member completion and colon command/:mode/:models argument completion; updated completion docs and black-box tests. Why: TASK-30 upgrades prefix-only completion to fzf-style middle-of-word/subsequence matching with deterministic prefix-first ranking while preserving insertion, cycling, no-match, case rules, underscore hiding, and architecture boundaries. Verification: gofmt -l . empty; go build ./...; go vet ./...; go test -race -count=1 ./...; go test -run '^TestArchitecture_' ./...; golangci-lint run ./... 0 issues; just lua-check; just man-check; just docs-site. Review: fresh reviewer round 1 5/5 ACs pass 0 blocking findings; round 2 final tree 5/5 ACs pass 0 blocking findings (docs contradiction fixed). Risks: command-name/:mode completion now matches uppercase queries case-insensitively, consistent with normalized lookup and documented.
<!-- SECTION:FINAL_SUMMARY:END -->
