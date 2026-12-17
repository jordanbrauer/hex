---
id: TASK-30
title: 'REPL: fuzzy (middle-of-word) completion'
status: To Do
assignee: []
created_date: '2026-12-04T21:06:00Z'
updated_date: '2026-12-17T04:12:00Z'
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
- [ ] #1 Completion matching finds middle-of-word/subsequence matches (for example an interior fragment of a Lua global/member or colon command) while ranking exact/prefix matches ahead of fuzzy matches and keeping deterministic ties; empty input/prefix preserves sorted all-candidate behavior.
- [ ] #2 Matching applies consistently to Lua globals and nested table member completion and colon command names/mode/model argument completions; existing case sensitivity is preserved per surface and underscore-prefixed Lua internals remain hidden.
- [ ] #3 Tab insertion range (prefixStart), single-candidate auto-completion, Shift+Tab cycling, no-match behavior, and colon-command fallback remain correct; no new external dependency.
- [ ] #4 Black-box tests cover middle-of-word Lua global/member matches, command/mode/model matches, ranking, case/underscore rules, no match, prefix replacement and cycling; docs/wiki REPL reference describes fuzzy completion.
- [ ] #5 gofmt/vet/build/race/arch/lint/docs checks pass.
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add deterministic fuzzy matching/ranking helper for completion candidates (reusable across core and Lua adapter) with prefix-first ordering. 2. Apply to Lua global/member completions and colon command/mode/model completions without changing insertion/cycling semantics. 3. Update tests/fixtures and docs/key hints. 4. Run gates, review, commit.
<!-- SECTION:PLAN:END -->
